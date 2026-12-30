package credential

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"
	"gorm.io/gorm"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

// Never extend this projection with account_ref or encrypted_cookie. The
// bridge reader has only column-level SELECT grants.
const siteColumns = "platform,id,intent_id,status,purposes,expires_at,confirmed_at"
const siteScope = " FROM credentials WHERE intent_id IS NOT NULL AND owner_id=? AND device_id=? "

func scanReceipt(row interface{ Scan(...any) error }) (d.Receipt, error) {
	var r d.Receipt
	err := row.Scan(&r.Platform, &r.CredentialID, &r.IntentID, &r.Status, pq.Array(&r.Purposes), &r.ExpiresAt, &r.ConfirmedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, d.ErrNotFound
	}
	r.Label = d.ReferenceLabel(r.Platform, r.CredentialID)
	return r, err
}

func (r *Repository) SiteSnapshot(ctx context.Context, q d.SiteQuery) (d.SiteSnapshot, error) {
	s := d.SiteSnapshot{Pending: map[string]d.Intent{}, History: map[string][]d.Receipt{}}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT statement_timestamp()").Row().Scan(&s.AsOf); err != nil {
			return err
		}
		if q.IntentID != "" || q.CredentialID != "" {
			predicate, id := "AND platform=? AND id=?", q.CredentialID
			if q.IntentID != "" {
				predicate, id = "AND platform=? AND intent_id=?", q.IntentID
			}
			receipt, err := scanReceipt(tx.Raw("SELECT "+siteColumns+siteScope+predicate, q.OwnerID, q.BrowserID, q.Platforms[0], id).Row())
			if err != nil {
				return err
			}
			s.Receipt = &receipt
		}
		if err := readPending(tx, q, s.Pending); err != nil {
			return err
		}
		// Bound the result to two candidates per requested site, regardless of
		// history size. The one-active-source index guarantees a unique current row.
		rows, err := tx.Raw(`SELECT `+siteColumns+` FROM (
			SELECT `+siteColumns+`, row_number() OVER (PARTITION BY platform
				ORDER BY (status='active' AND expires_at>?) DESC,confirmed_at DESC NULLS FIRST) AS position
			`+siteScope+`AND platform IN ?
		) ranked WHERE position<=2 ORDER BY platform,position`, s.AsOf, q.OwnerID, q.BrowserID, q.Platforms).Rows()
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			receipt, err := scanReceipt(rows)
			if err != nil {
				return err
			}
			s.History[receipt.Platform] = append(s.History[receipt.Platform], receipt)
		}
		return rows.Err()
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return d.SiteSnapshot{}, err
	}
	return s, nil
}

func readPending(tx *gorm.DB, q d.SiteQuery, pending map[string]d.Intent) error {
	rows, err := tx.Raw(`SELECT platform,pending_intent_id,confirm_before FROM account_authorizations
		WHERE owner_id=? AND device_id=? AND platform IN ? AND pending_intent_id IS NOT NULL`, q.OwnerID, q.BrowserID, q.Platforms).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var platform string
		var in d.Intent
		if err := rows.Scan(&platform, &in.IntentID, &in.ConfirmBefore); err != nil {
			return err
		}
		pending[platform] = in
	}
	return rows.Err()
}
