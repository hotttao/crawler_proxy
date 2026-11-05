package job

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	d "media_harness/crawler_proxy/biz/domain/job"
	"time"
)

type Repository struct{ db *gorm.DB }

func New(db *gorm.DB) *Repository { return &Repository{db} }

type row struct {
	ID, OwnerID, CredentialID, Platform, Operation, Status, ErrorCode string
	Params                                                            string
	CreatedAt                                                         time.Time
	FinishedAt                                                        *time.Time
	Partial                                                           bool
}

func (row) TableName() string { return "jobs" }

type resultRow struct {
	JobID         string
	ItemIndex     int
	Kind, Payload string
}

func (resultRow) TableName() string { return "job_results" }
func decode(v row) (d.Job, error) {
	j := d.Job{ID: v.ID, OwnerID: v.OwnerID, CredentialID: v.CredentialID, Platform: v.Platform, Operation: v.Operation, Status: v.Status, ErrorCode: v.ErrorCode, CreatedAt: v.CreatedAt, Partial: v.Partial}
	err := json.Unmarshal([]byte(v.Params), &j.Params)
	return j, err
}
func (r *Repository) Create(ctx context.Context, j d.Job) error {
	p, err := json.Marshal(j.Params)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(&row{ID: j.ID, OwnerID: j.OwnerID, CredentialID: j.CredentialID, Platform: j.Platform, Operation: j.Operation, Status: "queued", Params: string(p), CreatedAt: j.CreatedAt}).Error
}
func (r *Repository) Get(ctx context.Context, owner, id string) (d.Job, error) {
	var v row
	err := r.db.WithContext(ctx).Where("owner_id=? AND id=?", owner, id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Job{}, d.ErrNotFound
	}
	if err != nil {
		return d.Job{}, err
	}
	return decode(v)
}
func (r *Repository) List(ctx context.Context, owner string, limit, offset int) ([]d.Job, int, error) {
	var count int64
	var rows []row
	q := r.db.WithContext(ctx).Model(&row{}).Where("owner_id=?", owner)
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	items := make([]d.Job, 0, len(rows))
	for _, v := range rows {
		j, err := decode(v)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, j)
	}
	return items, int(count), nil
}
func (r *Repository) Results(ctx context.Context, owner, id string, limit, offset int) ([]d.Result, int, error) {
	if _, err := r.Get(ctx, owner, id); err != nil {
		return nil, 0, err
	}
	var count int64
	var rows []resultRow
	q := r.db.WithContext(ctx).Model(&resultRow{}).Where("job_id=?", id)
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Order("item_index").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	items := make([]d.Result, 0, len(rows))
	for _, v := range rows {
		items = append(items, d.Result{Kind: v.Kind, Payload: v.Payload})
	}
	return items, int(count), nil
}
func (r *Repository) Cancel(ctx context.Context, owner, id string) (d.Job, error) {
	err := r.db.WithContext(ctx).Model(&row{}).Where("owner_id=? AND id=? AND status IN ('queued','running')", owner, id).Updates(map[string]any{"status": gorm.Expr("CASE WHEN status='queued' THEN 'cancelled' ELSE 'cancelling' END"), "finished_at": gorm.Expr("CASE WHEN status='queued' THEN CURRENT_TIMESTAMP ELSE NULL END")}).Error
	if err != nil {
		return d.Job{}, err
	}
	return r.Get(ctx, owner, id)
}
func (r *Repository) Claim(ctx context.Context) (d.Job, error) {
	var value row
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("status='queued'").Order("created_at,id").First(&value).Error; err != nil {
			return err
		}
		return tx.Model(&value).Update("status", "running").Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Job{}, d.ErrNotFound
	}
	if err != nil {
		return d.Job{}, err
	}
	value.Status = "running"
	return decode(value)
}
func (r *Repository) Finish(ctx context.Context, j d.Job, status, code string, results []d.Result) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current row
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id=?", j.ID).Error; err != nil {
			return err
		}
		if current.Status != "running" && current.Status != "cancelling" {
			return nil
		}
		if current.Status == "cancelling" {
			status = "cancelled"
			code = ""
		}
		for i, v := range results {
			if err := tx.Create(&resultRow{JobID: j.ID, ItemIndex: i, Kind: v.Kind, Payload: v.Payload}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&current).Updates(map[string]any{"status": status, "error_code": code, "partial": status != "succeeded" && len(results) > 0, "finished_at": time.Now().UTC()}).Error
	})
}
func (r *Repository) Recover(ctx context.Context) error {
	return r.db.WithContext(ctx).Model(&row{}).Where("status IN ('running','cancelling')").Updates(map[string]any{"status": "interrupted", "error_code": "service_restarted", "finished_at": time.Now().UTC()}).Error
}
