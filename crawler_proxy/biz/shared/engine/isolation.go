package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/google/uuid"
)

var errBusy = errors.New("prior worker has not exited")

// The scheduler's database lock dies with the parent. A surviving child keeps
// this separate, inherited OS lock until exit. A new scheduler must check
// it before changing any running job to interrupted. Use a single host and
// the same private data directory across restarts.
func (p *Process) workerLock() (*os.File, error) {
	if err := os.MkdirAll(p.Data, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(p.Data, ".worker.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errBusy
	}
	return f, nil
}

func (p *Process) CheckRecovery(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lock, err := p.workerLock()
	if err != nil {
		return err
	}
	return lock.Close()
}

// Only remove this job's private directory after its final state is durable.
// A failed commit leaves the output in place for reconciliation.
func (p *Process) Cleanup(id string) error {
	if !p.Isolated || uuid.Validate(id) != nil || len(id) != 36 {
		return errors.New("invalid task directory")
	}
	if _, ok := p.owned.LoadAndDelete(id); !ok {
		return nil
	}
	root, err := os.OpenRoot(p.Data)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id)
}
