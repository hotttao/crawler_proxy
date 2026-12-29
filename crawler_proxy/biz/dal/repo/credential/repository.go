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
func (r *Repository) SaveCredential(ctx context.Context, v d.Credential) (d.Credential, error) {
	row := model.Credential{ID: v.ID, OwnerID: v.OwnerID, BrowserID: v.BrowserID, Platform: v.Platform, EncryptedCookie: v.EncryptedCookie, Status: v.Status, UpdatedAt: v.UpdatedAt}
	result := dal.FromContext(ctx, r.db).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "owner_id"}, {Name: "device_id"}, {Name: "platform"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "status = 'active'"}}},
		Where:       clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "credentials.intent_id IS NULL"}}},
		DoUpdates:   clause.AssignmentColumns([]string{"encrypted_cookie", "updated_at"}),
	}, clause.Returning{}).Create(&row)
	// Never update an Infra authorization in place with a misconfigured legacy DSN.
	if result.Error == nil && result.RowsAffected == 0 {
		return d.Credential{}, d.ErrUnavailable
	}
	v.ID = row.ID
	return v, result.Error
}
func (r *Repository) ListCredentials(ctx context.Context, owner string) ([]d.Credential, error) {
	var rows []model.Credential
	err := dal.FromContext(ctx, r.db).Select("id, owner_id, device_id, platform, status, updated_at").Where("intent_id IS NULL AND owner_id = ?", owner).Order("updated_at DESC, id").Find(&rows).Error
	result := make([]d.Credential, 0, len(rows))
	for _, v := range rows {
		result = append(result, d.Credential{ID: v.ID, OwnerID: v.OwnerID, BrowserID: v.BrowserID, Platform: v.Platform, Status: v.Status, UpdatedAt: v.UpdatedAt})
	}
	return result, err
}
func (r *Repository) RevokeCredential(ctx context.Context, owner, id string) error {
	result := dal.FromContext(ctx, r.db).Model(&model.Credential{}).Where("intent_id IS NULL AND owner_id = ? AND id = ?", owner, id).Update("status", "revoked")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return d.ErrNotFound
	}
	return nil
}
func (r *Repository) HasCredentials(ctx context.Context) (bool, error) {
	var count int64
	err := dal.FromContext(ctx, r.db).Model(&model.Credential{}).Count(&count).Error
	return count > 0, err
}

// GetCredential is private execution access; HTTP responses never expose its ciphertext.
func (r *Repository) GetCredential(ctx context.Context, owner, id string) (d.Credential, error) {
	var row model.Credential
	err := dal.FromContext(ctx, r.db).Where("intent_id IS NULL AND owner_id = ? AND id = ?", owner, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Credential{}, d.ErrNotFound
	}
	if err != nil {
		return d.Credential{}, err
	}
	return d.Credential{ID: row.ID, OwnerID: row.OwnerID, BrowserID: row.BrowserID, Platform: row.Platform, Status: row.Status, EncryptedCookie: row.EncryptedCookie, UpdatedAt: row.UpdatedAt}, nil
}
