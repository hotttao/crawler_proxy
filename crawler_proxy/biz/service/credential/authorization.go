package credential

import (
	"context"
	"crypto/cipher"
	"strings"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

// Authorizations serves only consent-bound credentials. It can answer metadata
// queries without loading the execution key.
type Authorizations struct {
	repo   d.AuthorizationRepository
	cipher cipher.AEAD
}

func NewAuthorizations(repo d.AuthorizationRepository, key cipher.AEAD) *Authorizations {
	return &Authorizations{repo, key}
}

func (s *Authorizations) List(ctx context.Context, owner string, limit, offset int) ([]d.Summary, int64, error) {
	if owner == "" || limit < 1 || limit > 20 || offset < 0 {
		return nil, 0, d.ErrInvalid
	}
	rows, total, err := s.repo.History(ctx, owner, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	items := make([]d.Summary, 0, len(rows))
	for _, a := range rows {
		items = append(items, a.Summary())
	}
	return items, total, nil
}

func (s *Authorizations) Accounts(ctx context.Context, owner, platform, operation string, comments bool) ([]d.Account, error) {
	if owner == "" || !d.ValidPlatform(platform) || (operation != "detail" && operation != "search") {
		return nil, d.ErrInvalid
	}
	rows, err := s.repo.Active(ctx, owner, platform)
	if err != nil {
		return nil, err
	}
	accounts := make([]d.Account, 0, len(rows))
	now := time.Now()
	for _, a := range rows {
		if a.Allows(owner, platform, operation, comments, now) {
			accounts = append(accounts, a.Summary().Account)
		}
	}
	return accounts, nil
}

func (s *Authorizations) Receipt(ctx context.Context, owner, intentID string) (d.Summary, error) {
	if owner == "" || uuid.Validate(intentID) != nil {
		return d.Summary{}, d.ErrInvalid
	}
	a, err := s.repo.ByIntent(ctx, owner, intentID)
	if err != nil {
		return d.Summary{}, err
	}
	return a.Summary(), nil
}

// Check and Release must run inside the admission transaction. Check never
// reads ciphertext. Release binds the material to this exact authorization.
func (s *Authorizations) allowed(ctx context.Context, owner, id, platform, operation string, comments bool) (d.Authorization, error) {
	if owner == "" || uuid.Validate(id) != nil {
		return d.Authorization{}, d.ErrInvalid
	}
	a, err := s.repo.LockReference(ctx, owner, id)
	if err != nil {
		return d.Authorization{}, err
	}
	if !a.Allows(owner, platform, operation, comments, time.Now()) {
		return d.Authorization{}, d.ErrUnavailable
	}
	return a, nil
}

func (s *Authorizations) Check(ctx context.Context, owner, id, platform, operation string, comments bool) error {
	_, err := s.allowed(ctx, owner, id, platform, operation, comments)
	return err
}

func AssociatedData(a d.Authorization) []byte {
	return []byte(strings.Join([]string{"infra", a.OwnerID, a.BrowserID, a.Platform, a.CredentialID, a.IntentID,
		a.AccountRef, strings.Join(a.Purposes, ","), a.ExpiresAt.UTC().Format(time.RFC3339Nano)}, "\x00"))
}

func (s *Authorizations) Release(ctx context.Context, owner, id, platform, operation string, comments bool) ([]byte, error) {
	if s.cipher == nil {
		return nil, d.ErrVerifierUnavailable
	}
	a, err := s.allowed(ctx, owner, id, platform, operation, comments)
	if err != nil {
		return nil, err
	}
	encrypted, err := s.repo.Material(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	plain, err := s.cipher.Open(nil, nil, encrypted, AssociatedData(a))
	if err != nil {
		return nil, d.ErrUnavailable
	}
	return plain, nil
}
