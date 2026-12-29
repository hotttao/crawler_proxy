package job

import (
	"context"
	"database/sql/driver"
	"time"

	d "media_harness/crawler_proxy/biz/domain/job"
)

// WithWorker pins a session (not a transaction) for the lifetime of this
// scheduler. A second instance cannot recover or claim the same queue.
// A lost session stops the worker before it can take another job.
func (r *Repository) WithWorker(ctx context.Context, run func(context.Context) error) error {
	pool, err := r.db.DB()
	if err != nil {
		return err
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// Never put a connection with a possible session lock back in the pool.
	discard := func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }) }
	var locked bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock('jobs'::regclass::oid::bigint)").Scan(&locked); err != nil {
		discard()
		return err
	}
	if !locked {
		return d.ErrWorkerBusy
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		var released bool
		if err := conn.QueryRowContext(unlockCtx, "SELECT pg_advisory_unlock('jobs'::regclass::oid::bigint)").Scan(&released); err != nil || !released {
			discard()
		}
	}()

	workerCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
				pingCtx, cancel := context.WithTimeout(workerCtx, time.Second)
				err := conn.PingContext(pingCtx)
				cancel()
				if err != nil {
					stop(err)
					return
				}
			}
		}
	}()
	err = run(workerCtx)
	stop(nil)
	<-done
	if ctx.Err() == nil && context.Cause(workerCtx) != context.Canceled {
		return context.Cause(workerCtx)
	}
	return err
}
