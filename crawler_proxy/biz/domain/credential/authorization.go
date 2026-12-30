package credential

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalid             = errors.New("invalid authorization request")
	ErrVerifierUnavailable = errors.New("authorization verifier unavailable")
)

type Request struct {
	BrowserID string    `json:"browser_id"`
	Platform  string    `json:"platform"`
	Purposes  []string  `json:"purposes"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Intent struct {
	IntentID      string    `json:"intent_id"`
	ConfirmBefore time.Time `json:"confirm_before"`
}

// Proof is provided only by a trusted verifier. The verifier transfers
// ownership of Material to the workflow, which clears it after use.
type Proof struct {
	OwnerID, IntentID, AccountRef string  `json:"-"`
	Request                       Request `json:"-"`
	Material                      []byte  `json:"-"`
}

type Account struct {
	CredentialID string    `json:"credential_id"`
	Platform     string    `json:"platform"`
	Label        string    `json:"label"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type Summary struct {
	Account
	IntentID  string   `json:"intent_id"`
	BrowserID string   `json:"browser_id"`
	Status    string   `json:"status"`
	Purposes  []string `json:"purposes"`
	Stopping  int64    `json:"stopping"`
}

type Authorization struct {
	OwnerID, CredentialID, IntentID, Status string
	AccountRef                              string `json:"-"`
	Request
}

func ReferenceLabel(platform, id string) string {
	// Use a public reference suffix. A short account_ref must never be revealed.
	return platform + " ••••" + id[:min(8, len(id))]
}

func (a Authorization) Summary() Summary {
	return Summary{
		Account: Account{CredentialID: a.CredentialID, Platform: a.Platform,
			Label: ReferenceLabel(a.Platform, a.CredentialID), ExpiresAt: a.ExpiresAt.UTC()},
		IntentID: a.IntentID, BrowserID: a.BrowserID, Status: a.Status, Purposes: slices.Clone(a.Purposes),
	}
}

func ValidPlatform(platform string) bool {
	switch platform {
	case "dy", "xhs", "ks", "bili", "wb", "tieba", "zhihu":
		return true
	}
	return false
}

func (r Request) Normalize() (Request, error) {
	id, err := uuid.Parse(r.BrowserID)
	if err != nil || id == uuid.Nil || !ValidPlatform(r.Platform) || len(r.Purposes) == 0 || len(r.Purposes) > 3 || r.ExpiresAt.IsZero() {
		return Request{}, ErrInvalid
	}
	r.BrowserID = id.String()
	r.ExpiresAt = r.ExpiresAt.UTC().Truncate(time.Second)
	r.Purposes = slices.Clone(r.Purposes)
	slices.Sort(r.Purposes)
	for i, p := range r.Purposes {
		if (p != "detail" && p != "search" && p != "comments") || (i > 0 && p == r.Purposes[i-1]) {
			return Request{}, ErrInvalid
		}
	}
	if len(r.Purposes) == 1 && r.Purposes[0] == "comments" {
		return Request{}, ErrInvalid
	}
	return r, nil
}

func (r Request) Equal(other Request) bool {
	return r.BrowserID == other.BrowserID && r.Platform == other.Platform &&
		r.ExpiresAt.Equal(other.ExpiresAt) && slices.Equal(r.Purposes, other.Purposes)
}

func (a Authorization) Allows(owner, platform, operation string, comments bool, now time.Time) bool {
	return owner != "" && a.OwnerID == owner && a.Platform == platform && ValidPlatform(platform) &&
		a.IntentID != "" && strings.TrimSpace(a.AccountRef) != "" && a.Status == "active" && now.Before(a.ExpiresAt) &&
		(operation == "detail" || operation == "search") && slices.Contains(a.Purposes, operation) &&
		(!comments || slices.Contains(a.Purposes, "comments"))
}

type AuthorizationRepository interface {
	SetIntent(context.Context, string, Request, Intent) error
	LockSource(context.Context, string, string, string) (Intent, Request, error)
	ClearIntent(context.Context, string, Request) error
	ByIntent(context.Context, string, string) (Authorization, error)
	LockReference(context.Context, string, string) (Authorization, error)
	LockActive(context.Context, string, Request) (Authorization, error)
	InsertAuthorization(context.Context, Authorization, []byte) error
	Terminate(context.Context, string, string, string) error
	Material(context.Context, string, string) ([]byte, error)
	History(context.Context, string, int, int) ([]Authorization, int64, error)
	Active(context.Context, string, string) ([]Authorization, error)
	Expired(context.Context, time.Time) ([]Authorization, error)
}
