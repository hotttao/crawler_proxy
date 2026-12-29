// Package authorize coordinates site consent and the termination of jobs bound
// to superseded, revoked or expired credentials.
package authorize

import (
	"bytes"
	"context"
	"crypto/cipher"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/credential"
	svc "media_harness/crawler_proxy/biz/service/credential"
)

// Verifier must verify the site account, display the exact scope to its owner
// and bind explicit consent to that account and intent. Neither method runs
// inside a database transaction. No production fallback accepts raw uploads.
type Verifier interface {
	Prepare(ctx context.Context, owner string, request d.Request, intent d.Intent) error
	Verify(ctx context.Context, owner, intentID, proof string) (d.Proof, error)
}

type Stopper interface {
	StopForCredential(ctx context.Context, owner, id string) (int64, error)
}

type Workflow struct {
	*svc.Authorizations
	repo     d.AuthorizationRepository
	tx       d.TxRunner
	cipher   cipher.AEAD
	verifier Verifier
	stopper  Stopper
}

func New(repo d.AuthorizationRepository, tx d.TxRunner, key cipher.AEAD, verifier Verifier, stopper Stopper) *Workflow {
	return &Workflow{svc.NewAuthorizations(repo, key), repo, tx, key, verifier, stopper}
}

func (w *Workflow) Begin(ctx context.Context, owner string, request d.Request) (d.Intent, error) {
	if w.verifier == nil || w.cipher == nil || w.stopper == nil {
		return d.Intent{}, d.ErrVerifierUnavailable
	}
	req, err := request.Normalize()
	if err != nil || owner == "" || !req.ExpiresAt.After(time.Now()) {
		return d.Intent{}, d.ErrInvalid
	}
	in := d.Intent{IntentID: uuid.NewString(), ConfirmBefore: time.Now().UTC().Add(5 * time.Minute).Truncate(time.Second)}
	if req.ExpiresAt.Before(in.ConfirmBefore) {
		in.ConfirmBefore = req.ExpiresAt
	}
	err = w.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := w.repo.SetIntent(ctx, owner, req, in); err != nil {
			return err
		}
		if !time.Now().Before(in.ConfirmBefore) {
			return d.ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return d.Intent{}, err
	}
	if err = w.verifier.Prepare(ctx, owner, req, in); err != nil {
		return d.Intent{}, d.ErrVerifierUnavailable
	}
	return in, nil
}

func (w *Workflow) Confirm(ctx context.Context, owner, intentID, proof string) (d.Summary, error) {
	if w.verifier == nil || w.cipher == nil || w.stopper == nil {
		return d.Summary{}, d.ErrVerifierUnavailable
	}
	if owner == "" || uuid.Validate(intentID) != nil || strings.TrimSpace(proof) == "" {
		return d.Summary{}, d.ErrInvalid
	}
	p, err := w.verifier.Verify(ctx, owner, intentID, proof)
	defer clear(p.Material)
	if err != nil {
		if errors.Is(err, d.ErrUnavailable) {
			return d.Summary{}, d.ErrUnavailable
		}
		return d.Summary{}, d.ErrVerifierUnavailable
	}
	req, err := p.Request.Normalize()
	if err != nil || p.OwnerID != owner || p.IntentID != intentID || strings.TrimSpace(p.AccountRef) == "" ||
		strings.ContainsRune(p.AccountRef, 0) || len(p.Material) > 65536 || len(bytes.TrimSpace(p.Material)) == 0 ||
		bytes.ContainsAny(p.Material, "\r\n\x00") {
		return d.Summary{}, d.ErrUnavailable
	}
	a := d.Authorization{OwnerID: owner, IntentID: intentID, AccountRef: p.AccountRef, Request: req,
		CredentialID: uuid.NewString(), Status: "active"}
	var result d.Summary
	err = w.tx.RunInTx(ctx, func(ctx context.Context) error {
		in, pending, err := w.repo.LockSource(ctx, owner, req.BrowserID, req.Platform)
		if errors.Is(err, d.ErrNotFound) {
			return d.ErrUnavailable
		}
		if err != nil {
			return err
		}
		// A consumed intent is a receipt, even after replacement or revocation.
		prior, err := w.repo.ByIntent(ctx, owner, intentID)
		if err == nil {
			if prior.AccountRef != p.AccountRef || !prior.Request.Equal(req) {
				return d.ErrUnavailable
			}
			result = prior.Summary()
			return nil
		}
		if !errors.Is(err, d.ErrNotFound) {
			return err
		}
		if in.IntentID != intentID || !pending.Equal(req) || !time.Now().Before(in.ConfirmBefore) {
			return d.ErrUnavailable
		}
		result = a.Summary()
		old, err := w.repo.LockActive(ctx, owner, req)
		if err == nil {
			result.Stopping, err = w.stop(ctx, old, "revoked")
			if err != nil {
				return err
			}
		} else if !errors.Is(err, d.ErrNotFound) {
			return err
		}
		// Locking prior jobs may have blocked beyond the confirmation window.
		if !time.Now().Before(in.ConfirmBefore) {
			return d.ErrUnavailable
		}
		encrypted := w.cipher.Seal(nil, nil, p.Material, svc.AssociatedData(a))
		if err = w.repo.InsertAuthorization(ctx, a, encrypted); err != nil {
			return err
		}
		return w.repo.ClearIntent(ctx, owner, req)
	})
	if err != nil {
		return d.Summary{}, err
	}
	return result, nil
}

// stop runs after the source and credential locks, before releasing either.
func (w *Workflow) stop(ctx context.Context, a d.Authorization, status string) (int64, error) {
	if w.stopper == nil {
		return 0, d.ErrVerifierUnavailable
	}
	if err := w.repo.Terminate(ctx, a.OwnerID, a.CredentialID, status); err != nil {
		return 0, err
	}
	return w.stopper.StopForCredential(ctx, a.OwnerID, a.CredentialID)
}

func (w *Workflow) Revoke(ctx context.Context, owner, id string) (d.Summary, error) {
	return w.terminate(ctx, owner, id, "revoked", false)
}

func (w *Workflow) Invalidate(ctx context.Context, owner, id string) (d.Summary, error) {
	return w.terminate(ctx, owner, id, "invalid", false)
}

func (w *Workflow) terminate(ctx context.Context, owner, id, status string, expiredOnly bool) (d.Summary, error) {
	if owner == "" || uuid.Validate(id) != nil {
		return d.Summary{}, d.ErrInvalid
	}
	var result d.Summary
	err := w.tx.RunInTx(ctx, func(ctx context.Context) error {
		a, err := w.repo.LockReference(ctx, owner, id)
		if err != nil {
			return err
		}
		result = a.Summary()
		// Late revocation must not clear a newer pending intent.
		if a.Status != "active" || (expiredOnly && time.Now().Before(a.ExpiresAt)) {
			return nil
		}
		result.Status = status
		result.Stopping, err = w.stop(ctx, a, status)
		if err != nil {
			return err
		}
		return w.repo.ClearIntent(ctx, owner, a.Request)
	})
	if err != nil {
		return d.Summary{}, err
	}
	return result, nil
}

func (w *Workflow) Expire(ctx context.Context) error {
	for {
		rows, err := w.repo.Expired(ctx, time.Now())
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, a := range rows {
			if _, err = w.terminate(ctx, a.OwnerID, a.CredentialID, "invalid", true); err != nil {
				return err
			}
		}
	}
}
