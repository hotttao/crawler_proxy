package credential

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"media_harness/crawler_proxy/biz/dal"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

var _ d.AuthorizationRepository = (*Repository)(nil)

// ON CONFLICT takes the source row lock even for two concurrent first intents.
func (r *Repository) SetIntent(ctx context.Context, owner string, req d.Request, in d.Intent) error {
	return dal.FromContext(ctx, r.db).Exec(`INSERT INTO account_authorizations
		(owner_id,device_id,platform,pending_intent_id,confirm_before,pending_purposes,pending_expires_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT (owner_id,device_id,platform) DO UPDATE SET
		pending_intent_id=EXCLUDED.pending_intent_id, confirm_before=EXCLUDED.confirm_before,
		pending_purposes=EXCLUDED.pending_purposes, pending_expires_at=EXCLUDED.pending_expires_at`,
		owner, req.BrowserID, req.Platform, in.IntentID, in.ConfirmBefore, pq.Array(req.Purposes), req.ExpiresAt).Error
}

func (r *Repository) LockSource(ctx context.Context, owner, browser, platform string) (d.Intent, d.Request, error) {
	var in d.Intent
	req := d.Request{BrowserID: browser, Platform: platform}
	var id sql.NullString
	var before, expires sql.NullTime
	err := dal.FromContext(ctx, r.db).Raw(`SELECT pending_intent_id,confirm_before,pending_purposes,pending_expires_at
		FROM account_authorizations WHERE owner_id=? AND device_id=? AND platform=? FOR UPDATE`,
		owner, browser, platform).Row().Scan(&id, &before, pq.Array(&req.Purposes), &expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = d.ErrNotFound
	}
	in.IntentID, in.ConfirmBefore, req.ExpiresAt = id.String, before.Time, expires.Time
	return in, req, err
}

func (r *Repository) ClearIntent(ctx context.Context, owner string, req d.Request) error {
	return dal.FromContext(ctx, r.db).Exec(`UPDATE account_authorizations SET pending_intent_id=NULL,
		confirm_before=NULL,pending_purposes=NULL,pending_expires_at=NULL
		WHERE owner_id=? AND device_id=? AND platform=?`, owner, req.BrowserID, req.Platform).Error
}

// All public projections and admission checks exclude the encrypted material.
const metadata = `SELECT owner_id,id,intent_id,status,account_ref,device_id,platform,purposes,expires_at
	FROM credentials WHERE intent_id IS NOT NULL `

func scanAuthorization(row interface{ Scan(...any) error }) (d.Authorization, error) {
	var a d.Authorization
	err := row.Scan(&a.OwnerID, &a.CredentialID, &a.IntentID, &a.Status, &a.AccountRef, &a.BrowserID,
		&a.Platform, pq.Array(&a.Purposes), &a.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = d.ErrNotFound
	}
	return a, err
}

func (r *Repository) ByIntent(ctx context.Context, owner, intent string) (d.Authorization, error) {
	return scanAuthorization(dal.FromContext(ctx, r.db).Raw(metadata+"AND owner_id=? AND intent_id=?", owner, intent).Row())
}

// LockReference participates in the caller's transaction. Locate the immutable
// source without locking the credential, then re-read the credential under lock.
func (r *Repository) LockReference(ctx context.Context, owner, id string) (d.Authorization, error) {
	db := dal.FromContext(ctx, r.db)
	if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return d.Authorization{}, gorm.ErrInvalidTransaction
	}
	var source int
	err := db.Raw(`SELECT 1 FROM account_authorizations a JOIN credentials c USING(owner_id,device_id,platform)
		WHERE c.owner_id=? AND c.id=? AND c.intent_id IS NOT NULL FOR UPDATE OF a`, owner, id).Row().Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return d.Authorization{}, d.ErrNotFound
	}
	if err != nil {
		return d.Authorization{}, err
	}
	return scanAuthorization(db.Raw(metadata+"AND owner_id=? AND id=? FOR UPDATE", owner, id).Row())
}

func (r *Repository) LockActive(ctx context.Context, owner string, req d.Request) (d.Authorization, error) {
	return scanAuthorization(dal.FromContext(ctx, r.db).Raw(metadata+`AND owner_id=? AND device_id=?
		AND platform=? AND status='active' FOR UPDATE`, owner, req.BrowserID, req.Platform).Row())
}

func (r *Repository) InsertAuthorization(ctx context.Context, a d.Authorization, encrypted []byte) error {
	return dal.FromContext(ctx, r.db).Exec(`INSERT INTO credentials
		(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at,intent_id,account_ref,purposes,expires_at,confirmed_at)
		VALUES (?,?,?,?,?,'active',clock_timestamp(),?,?,?,?,clock_timestamp())`, a.CredentialID, a.OwnerID, a.BrowserID, a.Platform,
		encrypted, a.IntentID, a.AccountRef, pq.Array(a.Purposes), a.ExpiresAt).Error
}

func (r *Repository) Terminate(ctx context.Context, owner, id, status string) error {
	result := dal.FromContext(ctx, r.db).Exec(`UPDATE credentials SET status=?,updated_at=clock_timestamp()
		WHERE owner_id=? AND id=? AND intent_id IS NOT NULL AND status='active'`, status, owner, id)
	if result.Error == nil && result.RowsAffected != 1 {
		return d.ErrUnavailable
	}
	return result.Error
}

func (r *Repository) Material(ctx context.Context, owner, id string) ([]byte, error) {
	var encrypted []byte
	err := dal.FromContext(ctx, r.db).Raw(`SELECT encrypted_cookie FROM credentials
		WHERE owner_id=? AND id=? AND intent_id IS NOT NULL AND status='active' AND expires_at>clock_timestamp()`,
		owner, id).Row().Scan(&encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		err = d.ErrUnavailable
	}
	return encrypted, err
}

func scanAuthorizations(q *gorm.DB) ([]d.Authorization, error) {
	rows, err := q.Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []d.Authorization
	for rows.Next() {
		a, err := scanAuthorization(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func (r *Repository) History(ctx context.Context, owner string, limit, offset int) ([]d.Authorization, int64, error) {
	var total int64
	var items []d.Authorization
	err := dal.FromContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("credentials").Where("owner_id=? AND intent_id IS NOT NULL", owner).Count(&total).Error; err != nil {
			return err
		}
		var err error
		items, err = scanAuthorizations(tx.Raw(metadata+"AND owner_id=? ORDER BY updated_at DESC,id LIMIT ? OFFSET ?", owner, limit, offset))
		return err
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return items, total, err
}

func (r *Repository) Active(ctx context.Context, owner, platform string) ([]d.Authorization, error) {
	return scanAuthorizations(dal.FromContext(ctx, r.db).Raw(metadata+`AND owner_id=? AND platform=?
		AND status='active' AND expires_at>clock_timestamp() ORDER BY updated_at DESC,id`, owner, platform))
}

// Do not lock a credential while looking for expired references. Each
// candidate is checked again in the regular source-first transaction.
func (r *Repository) Expired(ctx context.Context, now time.Time) ([]d.Authorization, error) {
	return scanAuthorizations(dal.FromContext(ctx, r.db).Raw(metadata+`AND status='active'
		AND expires_at<=? ORDER BY expires_at,id LIMIT 100`, now))
}
