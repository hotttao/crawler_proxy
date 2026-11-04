package dal

import (
	"context"
	"gorm.io/gorm"
)

type txKey struct{}
type TxRunner struct{ DB *gorm.DB }

func (t TxRunner) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return t.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(context.WithValue(ctx, txKey{}, tx)) })
}
func FromContext(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	}
	return db.WithContext(ctx)
}
