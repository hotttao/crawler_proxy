package credential

import (
	"context"
	"crypto/cipher"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

type Service struct {
	repo   d.Repository
	tx     d.TxRunner
	cipher cipher.AEAD
}

func New(repo d.Repository, tx d.TxRunner, cipher cipher.AEAD) *Service {
	return &Service{repo: repo, tx: tx, cipher: cipher}
}
func (s *Service) Upload(ctx context.Context, owner, browserID, platform, cookie string) (d.Credential, error) {
	// BrowserID is source metadata, never an authorization credential.
	aad := []byte(owner + "\x00" + browserID + "\x00" + platform)
	value := d.Credential{ID: uuid.NewString(), OwnerID: owner, BrowserID: browserID, Platform: platform, Status: "active", UpdatedAt: time.Now().UTC(), EncryptedCookie: s.cipher.Seal(nil, nil, []byte(cookie), aad)}
	var result d.Credential
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = s.repo.SaveCredential(ctx, value)
		return err
	})
	return result, err
}
func (s *Service) List(ctx context.Context, owner string) ([]d.Credential, error) {
	return s.repo.ListCredentials(ctx, owner)
}
func (s *Service) Revoke(ctx context.Context, owner, id string) error {
	return s.tx.RunInTx(ctx, func(ctx context.Context) error { return s.repo.RevokeCredential(ctx, owner, id) })
}
