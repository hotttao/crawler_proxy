package credential

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"media_harness/crawler_proxy/biz/dal"
	"media_harness/crawler_proxy/biz/dal/model"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

type Repository struct{ db *gorm.DB }

func New(db *gorm.DB) *Repository { return &Repository{db: db} }

// Legacy deployments with startup migration disabled may still be at 000004.
// Keep the schema stable between the probe and the operation, including a
// concurrent upgrade. Never infer legacy mode from a failed probe.
func (r *Repository) legacy(ctx context.Context, fn func(*gorm.DB, clause.Expr) error) error {
	db := dal.FromContext(ctx, r.db)
	run := func(tx *gorm.DB) error {
		if err := tx.Exec("LOCK TABLE credentials IN ACCESS SHARE MODE").Error; err != nil {
			return err
		}
		var scoped bool
		if err := tx.Raw(`SELECT EXISTS (SELECT FROM pg_attribute WHERE attrelid='credentials'::regclass
			AND attname='intent_id' AND NOT attisdropped)`).Row().Scan(&scoped); err != nil {
			return err
		}
		scope := clause.Expr{SQL: "TRUE"}
		if scoped {
			scope.SQL = "credentials.intent_id IS NULL"
		}
		return fn(tx, scope)
	}
	if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); ok {
		return run(db)
	}
	return db.Transaction(run)
}

func (r *Repository) SaveCredential(ctx context.Context, v d.Credential) (d.Credential, error) {
	row := model.Credential{ID: v.ID, OwnerID: v.OwnerID, BrowserID: v.BrowserID, Platform: v.Platform, EncryptedCookie: v.EncryptedCookie, Status: v.Status, UpdatedAt: v.UpdatedAt}
	err := r.legacy(ctx, func(tx *gorm.DB, scope clause.Expr) error {
		result := tx.Clauses(clause.OnConflict{
			Columns:     []clause.Column{{Name: "owner_id"}, {Name: "device_id"}, {Name: "platform"}},
			TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "status = 'active'"}}},
			Where:       clause.Where{Exprs: []clause.Expression{scope}},
			DoUpdates:   clause.AssignmentColumns([]string{"encrypted_cookie", "updated_at"}),
		}, clause.Returning{}).Create(&row)
		// Never update an Infra authorization in place with a misconfigured legacy DSN.
		if result.Error == nil && result.RowsAffected == 0 {
			return d.ErrUnavailable
		}
		return result.Error
	})
	if err != nil {
		return d.Credential{}, err
	}
	v.ID = row.ID
	return v, nil
}

func (r *Repository) ListCredentials(ctx context.Context, owner string) ([]d.Credential, error) {
	var rows []model.Credential
	err := r.legacy(ctx, func(tx *gorm.DB, scope clause.Expr) error {
		return tx.Select("id, owner_id, device_id, platform, status, updated_at").Where(scope).Where("owner_id = ?", owner).Order("updated_at DESC, id").Find(&rows).Error
	})
	result := make([]d.Credential, 0, len(rows))
	for _, v := range rows {
		result = append(result, d.Credential{ID: v.ID, OwnerID: v.OwnerID, BrowserID: v.BrowserID, Platform: v.Platform, Status: v.Status, UpdatedAt: v.UpdatedAt})
	}
	return result, err
}

func (r *Repository) RevokeCredential(ctx context.Context, owner, id string) error {
	return r.legacy(ctx, func(tx *gorm.DB, scope clause.Expr) error {
		result := tx.Model(&model.Credential{}).Where(scope).Where("owner_id = ? AND id = ?", owner, id).Update("status", "revoked")
		if result.Error == nil && result.RowsAffected == 0 {
			return d.ErrNotFound
		}
		return result.Error
	})
}

func (r *Repository) HasCredentials(ctx context.Context) (bool, error) {
	var count int64
	err := dal.FromContext(ctx, r.db).Model(&model.Credential{}).Count(&count).Error
	return count > 0, err
}

// GetCredential is private execution access; HTTP responses never expose its ciphertext.
func (r *Repository) GetCredential(ctx context.Context, owner, id string) (d.Credential, error) {
	var row model.Credential
	err := r.legacy(ctx, func(tx *gorm.DB, scope clause.Expr) error {
		return tx.Where(scope).Where("owner_id = ? AND id = ?", owner, id).First(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Credential{}, d.ErrNotFound
	}
	if err != nil {
		return d.Credential{}, err
	}
	return d.Credential{ID: row.ID, OwnerID: row.OwnerID, BrowserID: row.BrowserID, Platform: row.Platform, Status: row.Status, EncryptedCookie: row.EncryptedCookie, UpdatedAt: row.UpdatedAt}, nil
}
