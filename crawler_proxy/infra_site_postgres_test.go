//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	repo "media_harness/crawler_proxy/biz/dal/repo/credential"
	d "media_harness/crawler_proxy/biz/domain/credential"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

func TestBridgeSitePostgres(t *testing.T) {
	db := panelDatabase(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	migration := func(direction string) {
		t.Helper()
		sql, err := os.ReadFile("migrations/000007_authorization_confirmed_at." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	browser, other := uuid.NewString(), uuid.NewString()
	migration("down")
	legacy, old := uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO credentials(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at)
		VALUES (?,'p',?,'ks','private-material','active',now())`, legacy, browser)
	exec(`INSERT INTO credentials(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at,intent_id,account_ref,purposes,expires_at)
		VALUES (?,'p',?,'wb','private-material','invalid',now(),gen_random_uuid(),'private-account','{detail}',now()-interval '1 day')`, old, browser)
	migration("up")
	var n int
	if err := db.Raw("SELECT count(*) FROM credentials WHERE confirmed_at IS NOT NULL").Row().Scan(&n); err != nil || n != 0 {
		t.Fatal("invented historical timestamps", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	add := func(owner, source, site, state string, expires time.Time, confirmed any) (string, string) {
		t.Helper()
		id, intent := uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO credentials(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at,intent_id,account_ref,purposes,expires_at,confirmed_at)
			VALUES (?,?,?,?,'private-material',?,now(),?,'private-account','{detail}',?,?)`, id, owner, source, site, state, intent, expires, confirmed)
		return id, intent
	}
	revoked, intent := add("p", browser, "dy", "revoked", past, past)
	current, _ := add("p", browser, "dy", "active", future, now)
	foreign, _ := add("q", browser, "dy", "active", future, now)
	elsewhere, _ := add("p", other, "dy", "active", future, now)
	add("p", browser, "xhs", "active", past, past)
	add("p", browser, "bili", "invalid", past, past)
	add("p", browser, "bili", "revoked", future, past)
	add("p", browser, "zhihu", "invalid", future, now)
	add("p", browser, "zhihu", "revoked", past, nil)
	for _, site := range []string{"ks", "dy", "tieba"} {
		before := future
		if site == "tieba" {
			before = past
		}
		exec(`INSERT INTO account_authorizations VALUES ('p',?,?,gen_random_uuid(),?,'{detail}',?)`, browser, site, before, future)
	}

	// Use a dedicated DB connection under a synthetic NOLOGIN role. Its grants
	// are exactly those documented for the read-only bridge, including filters.
	role := "bridge_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	var schema string
	if err := db.Raw("SELECT current_schema()").Row().Scan(&schema); err != nil || !strings.HasPrefix(schema, "panel_test_") {
		t.Fatal("missing temporary schema", err)
	}
	exec("CREATE ROLE " + role + " NOLOGIN")
	t.Cleanup(func() {
		exec("REVOKE ALL ON credentials, account_authorizations FROM " + role)
		exec("REVOKE USAGE ON SCHEMA " + schema + " FROM " + role)
		exec("DROP ROLE " + role)
	})
	exec("GRANT USAGE ON SCHEMA " + schema + " TO " + role)
	exec("GRANT SELECT(owner_id,device_id,platform,id,intent_id,status,purposes,expires_at,confirmed_at) ON credentials TO " + role)
	exec("GRANT SELECT(owner_id,device_id,platform,pending_intent_id,confirm_before) ON account_authorizations TO " + role)
	err := db.Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		if err := conn.Exec("SET ROLE " + role).Error; err != nil {
			return err
		}
		defer conn.Exec("RESET ROLE")
		for _, sql := range []string{"SELECT encrypted_cookie FROM credentials", "SELECT account_ref FROM credentials", "SELECT pending_purposes FROM account_authorizations", "UPDATE credentials SET status='revoked' WHERE false"} {
			if err := conn.Exec(sql).Error; err == nil || !strings.Contains(err.Error(), "42501") {
				t.Fatalf("expected permission denied for %s, got %v", sql, err)
			}
		}
		api, _ := services(conn, false, nil, nil, nil)
		api.Bridge = true
		f := newServices(t, api)
		invoke := func(op string, sites []string, args string, status int) *pb.CatalogData {
			t.Helper()
			token := f.bridgeBearer(t, "p", browser, op, sites, nil)
			raw := f.call(t, "POST", catalogPath, token, fmt.Sprintf(`{"operation":%q,"arguments":%s}`, op, args), status)
			for _, private := range []string{"private-", browser, other, foreign, elsewhere, legacy, "account_ref", "cookie", "proof_ref", "browser_id", "stopping"} {
				if strings.Contains(raw, private) {
					t.Fatalf("private field: %s", raw)
				}
			}
			var response pb.CatalogResponse
			if err := json.Unmarshal([]byte(raw), &response); err != nil || response.CorrelationId != "site-query" {
				t.Fatal(raw)
			}
			if status == 404 {
				if response.Error.GetCode() != "not_found" || response.Data != nil {
					t.Fatal(raw)
				}
				return nil
			}
			if _, err := time.Parse(time.RFC3339Nano, response.Data.GetAsOf()); err != nil {
				t.Fatal(raw)
			}
			if op == siteReceipt && (response.Data.Site == nil || response.Data.Receipt == nil || strings.Contains(raw, `"items"`)) {
				t.Fatal(raw)
			}
			return response.Data
		}
		sites := []string{"dy", "ks", "xhs", "wb", "tieba", "bili", "zhihu"}
		data := invoke(siteList, sites, `{"platforms":["ks","dy","xhs","wb","bili","zhihu","tieba"]}`, 200)
		if len(data.Items) != 7 {
			t.Fatal(data)
		}
		for i, state := range []string{"none", "active", "expired", "invalid", "unknown", "unknown", "none"} {
			item := data.Items[i]
			if item.State != state || item.Actions == nil || len(item.Actions) != 0 || item.GetLogin().GetState() != "unchecked" || item.Execution == nil || item.Execution.Ready || item.Execution.Operations == nil || len(item.Execution.Operations) != 0 {
				t.Fatal(item)
			}
			if (i < 2) != (item.Progress == "started") || (i < 2) != (item.IntentId != "" && item.ConfirmBefore != "") {
				t.Fatal(item)
			}
			if (state == "active") != (item.Current != nil) {
				t.Fatal(item)
			}
			if state == "unknown" && (item.Reason != "history_ambiguous" || item.LastConfirmed != nil) {
				t.Fatal(item)
			}
		}
		if data.Items[1].Current.CredentialId != current || data.Items[3].LastConfirmed.GetCredentialId() != old || data.Items[3].LastConfirmed.ConfirmedAt != "" {
			t.Fatal(data)
		}
		for _, ref := range []string{foreign, elsewhere, legacy, old, uuid.NewString()} {
			invoke(siteReceipt, []string{"dy"}, fmt.Sprintf(`{"platform":"dy","credential_id":%q}`, ref), 404)
		}
		invoke(siteReceipt, []string{"ks"}, fmt.Sprintf(`{"platform":"ks","credential_id":%q}`, legacy), 404)
		for key, id := range map[string]string{"intent_id": intent, "credential_id": revoked} {
			result := invoke(siteReceipt, []string{"dy"}, fmt.Sprintf(`{"platform":"dy",%q:%q}`, key, id), 200)
			if result.Receipt.Status != "revoked" || result.Receipt.ConfirmedAt != past.Format(time.RFC3339) || result.Receipt.CredentialId != revoked || result.Site.Current.GetCredentialId() != current {
				t.Fatal(result)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Commit a competing change between the precise read and the summary read.
func TestBridgeConsistentSnapshot(t *testing.T) {
	db := panelDatabase(t)
	id, browser := uuid.NewString(), uuid.NewString()
	if err := db.Exec(`INSERT INTO credentials (id,owner_id,device_id,platform,encrypted_cookie,status,updated_at,intent_id,account_ref,purposes,expires_at)
		VALUES (?,'p',?,'dy','fixture','active',now(),gen_random_uuid(),'fixture','{detail}',now()+interval '1 hour')`, id, browser).Error; err != nil {
		t.Fatal(err)
	}
	changed := false
	err := db.Callback().Row().After("gorm:row").Register("test:competing-revocation", func(tx *gorm.DB) {
		if !changed && strings.Contains(tx.Statement.SQL.String(), "AND id=") {
			result := db.Exec("UPDATE credentials SET status='revoked' WHERE id=?", id)
			if result.Error != nil || result.RowsAffected != 1 {
				t.Fatal(result.Error)
			}
			changed = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := repo.New(db)
	for _, want := range []string{"active", "revoked"} {
		snapshot, err := reader.SiteSnapshot(t.Context(), d.SiteQuery{OwnerID: "p", BrowserID: browser, Platforms: []string{"dy"}, CredentialID: id})
		if err != nil || !changed || snapshot.Receipt.Status != want || snapshot.Status("dy").State != want {
			t.Fatalf("mixed read, want %s, got %+v, %v", want, snapshot, err)
		}
	}
}
