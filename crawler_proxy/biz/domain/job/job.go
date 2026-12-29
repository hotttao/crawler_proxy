package job

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("job not found")
var ErrInvalidStatus = errors.New("invalid job status")
var ErrEngineUnavailable = errors.New("engine unavailable")

// ValidStatus matches the jobs.status constraint. An omitted filter is handled separately.
func ValidStatus(status string) bool {
	switch status {
	case "queued", "running", "cancelling", "succeeded", "failed", "cancelled", "interrupted":
		return true
	}
	return false
}

type Params struct {
	Keywords string
	URLs     []string
	MaxItems int
	Comments bool
}
type Job struct {
	RequestKey                                                        string
	ID, OwnerID, CredentialID, Platform, Operation, Status, ErrorCode string
	Params                                                            Params
	CreatedAt                                                         time.Time
	FinishedAt                                                        *time.Time
	Partial                                                           bool
}
type Result struct {
	ItemIndex     int
	Kind, Payload string
}
type Repository interface {
	Create(context.Context, Job) error
	List(context.Context, string, int, int) ([]Job, int, error)
	Get(context.Context, string, string) (Job, error)
	Results(context.Context, string, string, int, int) ([]Result, int, error)
	Cancel(context.Context, string, string) (Job, error)
	Claim(context.Context) (Job, error)
	Finish(context.Context, Job, string, string, []Result) error
	Recover(context.Context) error
}
