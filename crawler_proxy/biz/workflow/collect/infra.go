package collect

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/job"
)

type Grants interface {
	Check(ctx context.Context, owner, id, platform, operation string, comments bool) error
	Release(ctx context.Context, owner, id, platform, operation string, comments bool) ([]byte, error)
}

type TxRunner interface {
	RunInTx(context.Context, func(context.Context) error) error
}

type Repository interface {
	Create(context.Context, d.Job) error
	ByRequestKey(ctx context.Context, owner, key string) (d.Job, error)
	Get(ctx context.Context, owner, id string) (d.Job, error)
	LockJob(ctx context.Context, owner, id string) (d.Job, error)
	Cancel(ctx context.Context, owner, id string) (d.Job, error)
	ClaimInfra(context.Context) (d.Job, error)
	Finish(context.Context, d.Job, string, string, []d.Result) error
	RecoverInfra(context.Context) error
	WithWorker(context.Context, func(context.Context) error) error
}

type Infra struct {
	repo   Repository
	tx     TxRunner
	grants Grants
	engine Engine
	paused atomic.Bool
}

func New(repo Repository, tx TxRunner, grants Grants, engine Engine) *Infra {
	return &Infra{repo: repo, tx: tx, grants: grants, engine: engine}
}

// Pause disables new submissions without invalidating existing receipts.
// Production starts paused until the worker has the lock and recovery is done.
func (w *Infra) Pause() { w.paused.Store(true) }

func (w *Infra) Ready() bool {
	return !w.paused.Load() && w.grants != nil && w.engine != nil && w.engine.Ready()
}

func (w *Infra) Receipt(ctx context.Context, owner, key string) (d.Job, error) {
	if strings.TrimSpace(owner) == "" || !d.ValidRequestKey(key) {
		return d.Job{}, d.ErrInvalidSubmission
	}
	return w.repo.ByRequestKey(ctx, owner, key)
}

func (w *Infra) Cancel(ctx context.Context, owner, id string) (d.Job, error) {
	if strings.TrimSpace(owner) == "" || len(id) != 36 || uuid.Validate(id) != nil {
		return d.Job{}, d.ErrInvalidSubmission
	}
	return w.repo.Cancel(ctx, owner, id)
}

func replay(original, submitted d.Job) (d.Job, bool, error) {
	if !original.SameIntent(submitted) {
		return d.Job{}, false, d.ErrConflict
	}
	return original, true, nil
}

// Submit consults the receipt before checking current availability. A retry
// cannot select a replacement credential or start a second job.
func (w *Infra) Submit(ctx context.Context, request d.Job) (d.Job, bool, error) {
	j, err := d.Submission(request)
	if err != nil {
		return d.Job{}, false, err
	}
	original, err := w.Receipt(ctx, j.OwnerID, j.RequestKey)
	if err == nil {
		return replay(original, j)
	}
	if !errors.Is(err, d.ErrNotFound) {
		return d.Job{}, false, err
	}
	if !w.Ready() {
		return d.Job{}, false, d.ErrEngineUnavailable
	}
	j.ID, j.Status = uuid.NewString(), "queued"
	err = w.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := w.check(ctx, j); err != nil {
			return err
		}
		j.CreatedAt = time.Now().UTC()
		return w.repo.Create(ctx, j)
	})
	if err != nil {
		// A competing request may have won while this transaction waited for
		// the grant, or the connection may have failed during COMMIT.
		if original, readErr := w.Receipt(ctx, j.OwnerID, j.RequestKey); readErr == nil {
			return replay(original, j)
		} else if !errors.Is(readErr, d.ErrNotFound) {
			return d.Job{}, false, readErr
		}
		return d.Job{}, false, err
	}
	return j, false, nil
}

func (w *Infra) check(ctx context.Context, j d.Job) error {
	return w.grants.Check(ctx, j.OwnerID, j.CredentialID, j.Platform, j.Operation, j.Params.Comments)
}
