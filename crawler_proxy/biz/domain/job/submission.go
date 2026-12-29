package job

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrInvalidSubmission = errors.New("invalid submission")
	ErrConflict          = errors.New("request key conflict")
	ErrWorkerBusy        = errors.New("another worker is running")
	ErrInvalidTransition = errors.New("invalid job transition")
	requestKey           = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	// Never follow arbitrary links, query strings, fragments or short redirects.
	douyinDetail = regexp.MustCompile(`^(https://www\.douyin\.com/video/)?[0-9]{15,25}$`)
)

func ValidRequestKey(key string) bool { return requestKey.MatchString(key) }

// ValidateSubmission checks the entire supported shape before any item in a
// batch is accepted. Zero MaxItems represents an omitted optional parameter.
func ValidateSubmission(j Job) error {
	p := j.Params
	if strings.TrimSpace(j.OwnerID) == "" || !ValidRequestKey(j.RequestKey) ||
		len(j.CredentialID) != 36 || uuid.Validate(j.CredentialID) != nil ||
		j.Platform != "dy" || j.Operation != "detail" || p.Comments || p.Keywords != "" ||
		p.MaxItems < 0 || p.MaxItems > 100 || len(p.URLs) != 1 ||
		len(p.URLs[0]) > 4096 || !douyinDetail.MatchString(p.URLs[0]) {
		return ErrInvalidSubmission
	}
	return nil
}

// Submission retains only client-supplied intent and the verified owner.
func Submission(j Job) (Job, error) {
	if err := ValidateSubmission(j); err != nil {
		return Job{}, err
	}
	p := j.Params
	p.URLs = slices.Clone(p.URLs)
	if p.MaxItems == 0 {
		p.MaxItems = 20
	}
	return Job{OwnerID: j.OwnerID, RequestKey: j.RequestKey, CredentialID: strings.ToLower(j.CredentialID),
		Platform: j.Platform, Operation: j.Operation, Params: p}, nil
}

func (j Job) SameIntent(other Job) bool {
	return j.OwnerID == other.OwnerID && j.RequestKey == other.RequestKey &&
		j.CredentialID == other.CredentialID && j.Platform == other.Platform && j.Operation == other.Operation &&
		j.Params.Keywords == other.Params.Keywords && j.Params.Comments == other.Params.Comments &&
		j.Params.MaxItems == other.Params.MaxItems && slices.Equal(j.Params.URLs, other.Params.URLs)
}

func (j Job) Terminal() bool {
	switch j.Status {
	case "succeeded", "failed", "cancelled", "interrupted":
		return true
	}
	return false
}
