package job

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"media_harness/crawler_proxy/biz/dal"
	d "media_harness/crawler_proxy/biz/domain/job"
)

// StopForCredential runs after the authorization root and original credential
// have been locked. A failed update must roll the entire revocation back.
func (r *Repository) StopForCredential(ctx context.Context, owner, id string) (int64, error) {
	db := dal.FromContext(ctx, r.db)
	if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return 0, gorm.ErrInvalidTransaction
	}
	res := db.Exec(`WITH active AS (
		SELECT id FROM jobs WHERE owner_id = ? AND credential_id = ?
			AND status IN ('queued', 'running', 'cancelling')
		ORDER BY id FOR UPDATE
	)
	UPDATE jobs AS j SET
		status = CASE WHEN j.status = 'queued' THEN 'cancelled' ELSE 'cancelling' END,
		finished_at = CASE WHEN j.status = 'queued' THEN CURRENT_TIMESTAMP ELSE NULL END
	FROM active WHERE j.id = active.id`, owner, id)
	return res.RowsAffected, res.Error
}

func (r *Repository) ByRequestKey(ctx context.Context, owner, key string) (d.Job, error) {
	var v row
	err := dal.FromContext(ctx, r.db).Where("owner_id = ? AND request_key = ?", owner, key).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Job{}, d.ErrNotFound
	}
	if err != nil {
		return d.Job{}, err
	}
	return decode(v)
}

func (r *Repository) LockJob(ctx context.Context, owner, id string) (d.Job, error) {
	db := dal.FromContext(ctx, r.db)
	if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return d.Job{}, gorm.ErrInvalidTransaction
	}
	return get(db.Clauses(clause.Locking{Strength: "UPDATE"}), owner, id)
}
