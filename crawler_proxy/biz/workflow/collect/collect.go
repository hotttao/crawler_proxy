package collect

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/job"
)

type Credentials interface {
	ResolveForExecution(context.Context, string, string, string) ([]byte, error)
}
type Engine interface {
	Ready() bool
	Run(context.Context, d.Job, []byte) ([]d.Result, error)
}
type Workflow struct {
	Repo        d.Repository
	Credentials Credentials
	Engine      Engine
}

func (w *Workflow) Submit(ctx context.Context, j d.Job) (d.Job, error) {
	if !w.Engine.Ready() {
		return d.Job{}, d.ErrEngineUnavailable
	}
	cookie, err := w.Credentials.ResolveForExecution(ctx, j.OwnerID, j.CredentialID, j.Platform)
	if err != nil {
		return d.Job{}, err
	}
	clear(cookie)
	j.ID = uuid.NewString()
	j.Status = "queued"
	j.CreatedAt = time.Now().UTC()
	return j, w.Repo.Create(ctx, j)
}
func (w *Workflow) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		j, err := w.Repo.Claim(ctx)
		if errors.Is(err, d.ErrNotFound) {
			continue
		}
		if err != nil {
			log.Print("job queue unavailable")
			continue
		}
		cookie, err := w.Credentials.ResolveForExecution(ctx, j.OwnerID, j.CredentialID, j.Platform)
		if err != nil {
			if e := w.Repo.Finish(ctx, j, "failed", "credential_unavailable", nil); e != nil {
				log.Print("job completion persistence failed")
			}
			continue
		}
		results, status, code := execute(ctx, w.Engine, j, cookie, func(ctx context.Context) error {
			current, err := w.Repo.Get(ctx, j.OwnerID, j.ID)
			if err == nil && current.Status == "cancelling" {
				return d.ErrInvalidTransition
			}
			return nil
		})
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if e := w.Repo.Finish(finishCtx, j, status, code, results); e != nil {
			log.Print("job completion persistence failed")
		}
		finishCancel()
	}
}

// execute is the common process boundary. The caller supplies its own
// mode-specific stop check. No database transaction spans engine execution.
func execute(ctx context.Context, engine Engine, j d.Job, material []byte, check func(context.Context) error) ([]d.Result, string, string) {
	defer clear(material)
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		poll := time.NewTicker(250 * time.Millisecond)
		defer poll.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-poll.C:
				if check(runCtx) != nil {
					cancel()
					return
				}
			}
		}
	}()
	results, err := engine.Run(runCtx, j, material)
	stopped := runCtx.Err() != nil
	cancel()
	<-done
	switch {
	case ctx.Err() != nil:
		return results, "interrupted", "service_stopped"
	case stopped || err != nil:
		return results, "failed", "engine_error"
	default:
		return results, "succeeded", ""
	}
}
