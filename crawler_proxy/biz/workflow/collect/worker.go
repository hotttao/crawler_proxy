package collect

import (
	"context"
	"errors"
	"log"
	"time"

	d "media_harness/crawler_proxy/biz/domain/job"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
)

func (w *Infra) Run(ctx context.Context) error {
	if w.grants == nil || w.engine == nil || !w.engine.Ready() {
		return d.ErrEngineUnavailable
	}
	return w.repo.WithWorker(ctx, func(ctx context.Context) error {
		if checker, ok := w.engine.(interface{ CheckRecovery(context.Context) error }); ok {
			if err := checker.CheckRecovery(ctx); err != nil {
				return err
			}
		}
		if err := w.repo.RecoverInfra(ctx); err != nil {
			return err
		}
		w.paused.Store(false)
		defer w.Pause()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				if err := w.next(ctx); err != nil && !errors.Is(err, d.ErrNotFound) {
					log.Print("Infra job queue unavailable")
				}
			}
		}
	})
}

// RunOne processes at most one queued task, without recovering other jobs.
func (w *Infra) RunOne(ctx context.Context) error {
	return w.repo.WithWorker(ctx, w.next)
}

// admit never releases material without both locks. No bytes leave this
// function until the admission transaction has committed.
func (w *Infra) admit(ctx context.Context, j d.Job) ([]byte, error) {
	var material []byte
	err := w.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := w.check(ctx, j); err != nil {
			return err
		}
		current, err := w.repo.LockJob(ctx, j.OwnerID, j.ID)
		if err != nil {
			return err
		}
		if current.Status != "running" || !current.SameIntent(j) {
			return d.ErrInvalidTransition
		}
		material, err = w.grants.Release(ctx, j.OwnerID, j.CredentialID, j.Platform, j.Operation, j.Params.Comments)
		if err == nil && len(material) == 0 {
			return d.ErrInvalidTransition
		}
		return err
	})
	if err != nil {
		clear(material)
		return nil, err
	}
	return material, nil
}

func (w *Infra) active(ctx context.Context, j d.Job) error {
	return w.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := w.check(ctx, j); err != nil {
			return err
		}
		current, err := w.repo.Get(ctx, j.OwnerID, j.ID)
		if err != nil {
			return err
		}
		if current.Status != "running" || !current.SameIntent(j) {
			return d.ErrInvalidTransition
		}
		return nil
	})
}

func (w *Infra) next(ctx context.Context) error {
	if !w.Ready() {
		return d.ErrEngineUnavailable
	}
	j, err := w.repo.ClaimInfra(ctx)
	if err != nil {
		return err
	}
	if d.ValidateSubmission(j) != nil {
		return w.persist(j, "failed", "invalid_submission", nil)
	}
	material, err := w.admit(ctx, j)
	if err != nil {
		return w.persist(j, "failed", "credential_unavailable", nil)
	}
	// Recheck after the admission commit: a stop may have won before launch.
	if err := w.active(ctx, j); err != nil || ctx.Err() != nil {
		clear(material)
		return w.persist(j, "failed", "credential_unavailable", nil)
	}
	results, status, code := execute(ctx, w.engine, j, material, func(ctx context.Context) error {
		return w.active(ctx, j)
	})
	for i, result := range results {
		results[i], err = jobsvc.ForStorage(j.Platform, result)
		if err != nil {
			results, status, code = nil, "failed", "invalid_output"
			break
		}
	}
	if err := w.persist(j, status, code, results); err != nil {
		return err
	}
	if cleaner, ok := w.engine.(interface{ Cleanup(string) error }); ok {
		return cleaner.Cleanup(j.ID)
	}
	return nil
}

// Persist only the original output. After an unknown commit outcome consult
// the terminal state before any retry, never the external engine.
func (w *Infra) persist(j d.Job, status, code string, results []d.Result) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 100 * time.Millisecond):
			}
		}
		err = w.repo.Finish(ctx, j, status, code, results)
		if err == nil {
			return nil
		}
		current, readErr := w.repo.Get(ctx, j.OwnerID, j.ID)
		if readErr != nil {
			return readErr
		}
		if current.Terminal() {
			return nil
		}
	}
	return err
}
