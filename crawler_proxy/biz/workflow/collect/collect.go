package collect

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"log"
	d "media_harness/crawler_proxy/biz/domain/job"
	"time"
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
		runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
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
					current, e := w.Repo.Get(runCtx, j.OwnerID, j.ID)
					if e == nil && current.Status == "cancelling" {
						cancel()
						return
					}
				}
			}
		}()
		results, runErr := w.Engine.Run(runCtx, j, cookie)
		cancel()
		<-done
		clear(cookie)
		status, code := "succeeded", ""
		if runErr != nil {
			status, code = "failed", "engine_error"
		}
		if ctx.Err() != nil {
			status, code = "interrupted", "service_stopped"
		}
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if e := w.Repo.Finish(finishCtx, j, status, code, results); e != nil {
			log.Print("job completion persistence failed")
		}
		finishCancel()
	}
}
