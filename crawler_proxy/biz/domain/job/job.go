package job

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("job not found")
var ErrEngineUnavailable = errors.New("engine unavailable")

type Params struct {
	Keywords string
	URLs     []string
	MaxItems int
	Comments bool
}
type Job struct {
	ID, OwnerID, CredentialID, Platform, Operation, Status, ErrorCode string
	Params                                                            Params
	CreatedAt                                                         time.Time
	Partial                                                           bool
}
type Result struct{ Kind, Payload string }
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
