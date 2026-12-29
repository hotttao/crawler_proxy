//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"media_harness/crawler_proxy/biz/dal"
	jobrepo "media_harness/crawler_proxy/biz/dal/repo/job"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

func panelDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("CRAWLER_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("CRAWLER_TEST_DATABASE_URL is required")
	}
	base, err := dal.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := base.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	schema := "panel_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	if err := dal.Migrate("migrations", u.String()); err != nil {
		t.Fatal(err)
	}
	db, err := dal.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	dbConn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbConn.Close() })
	return db
}

// Use a disposable schema and signed panel credentials for the complete read path.
func TestInfraPostgres(t *testing.T) {
	db := panelDatabase(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	alice, running, bob, absent := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	ca, cb, browser := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO credentials(id,owner_id,device_id,platform,encrypted_cookie,status,updated_at)
		VALUES (?, 'alice', ?, 'dy', 'synthetic', 'active', now()),(?, 'bob', ?, 'dy', 'synthetic', 'active', now())`, ca, browser, cb, browser)
	exec(`INSERT INTO jobs(id,owner_id,credential_id,platform,operation,params,status,partial,created_at,finished_at) VALUES
		(?, 'alice', ?, 'dy', 'detail', '{"keywords":"secret"}', 'failed',true, '2026-01-01Z','2026-01-02Z'),
		(?, 'alice', ?, 'dy', 'detail', '{}', 'running',false,'2026-01-03Z',NULL),
		(?, 'bob', ?, 'dy', 'detail', '{}', 'failed',true,'2026-01-04Z','2026-01-05Z')`, alice, ca, running, ca, bob, cb)
	exec(`INSERT INTO job_results(job_id,item_index,kind,payload) VALUES
		(?,0,'douyin_aweme','{"aweme_id":"A","title":"sample","cookie":"secret","path":"/secret"}'),
		(?,1,'douyin_products','{"aweme_id":"A","has_product":false,"products":[],"token":"secret"}'),
		(?,0,'douyin_aweme','{"aweme_id":"B","title":"bob-only"}')`, alice, alice, bob)

	f := newPanel(t, jobsvc.New(jobrepo.New(db)))
	call := func(owner, op, args string, want int) *pb.CatalogResponse {
		t.Helper()
		token := f.bearer(t, owner, "/v1/catalog", op)
		raw := f.call(t, "POST", "/v1/catalog", token, fmt.Sprintf(`{"operation":%q,"arguments":%s}`, op, args), want)
		for _, private := range []string{ca, cb, browser, "secret", "owner_id", "credential_id", "payload", "cookie", "token", "params"} {
			if strings.Contains(raw, private) {
				t.Fatal("private field in response")
			}
		}
		if owner == "alice" && (strings.Contains(raw, bob) || strings.Contains(raw, "bob-only")) {
			t.Fatal("returned another owner's data")
		}
		res := new(pb.CatalogResponse)
		if err := json.Unmarshal([]byte(raw), res); err != nil {
			t.Fatal(err)
		}
		if want == 200 && res.Data == nil || want != 200 && (res.Data != nil || res.Error == nil || res.CorrelationId != "test-call") {
			t.Fatal(raw)
		}
		return res
	}
	list := func(owner, args string) *pb.CatalogData { return call(owner, "list_crawl_jobs", args, 200).Data }
	if page := list("alice", `{"limit":1}`); page.GetTotal() != 2 || page.GetNextOffset() != 1 || len(page.Items) != 1 || page.Items[0].JobId != running {
		t.Fatal(page)
	}
	if page := list("alice", `{"limit":1,"offset":1}`); page.GetTotal() != 2 || page.NextOffset != nil || len(page.Items) != 1 || page.Items[0].JobId != alice || page.Items[0].FinishedAt != "2026-01-02T00:00:00Z" {
		t.Fatal(page)
	}
	if page := list("alice", `{"status":"failed"}`); page.GetTotal() != 1 || len(page.Items) != 1 || page.Items[0].JobId != alice {
		t.Fatal(page)
	}
	if page := list("bob", "{}"); page.GetTotal() != 1 || len(page.Items) != 1 || page.Items[0].JobId != bob {
		t.Fatal(page)
	}
	batch := call("alice", "get_crawl_jobs", fmt.Sprintf(`{"job_ids":[%q,%q,%q]}`, bob, alice, absent), 200).Data.Items
	if len(batch) != 3 || batch[1].GetData().GetJobId() != alice || batch[1].GetIndex() != 1 {
		t.Fatal(batch)
	}
	for _, i := range []int{0, 2} {
		if batch[i].Index == nil || int(batch[i].GetIndex()) != i || batch[i].Data != nil || batch[i].GetError().GetCode() != "not_found" {
			t.Fatal(batch[i])
		}
	}
	results := func(id string, offset, want int) *pb.CatalogResponse {
		return call("alice", "list_crawl_results", fmt.Sprintf(`{"job_id":%q,"limit":1,"offset":%d}`, id, offset), want)
	}
	for _, id := range []string{bob, absent} {
		if got := results(id, 0, 404); got.Error.Code != "not_found" || got.Error.Retryable {
			t.Fatal(got)
		}
	}
	if page := results(alice, 0, 200).Data; page.GetStatus() != "failed" || !page.GetPartial() || page.GetTotal() != 2 || page.GetNextOffset() != 1 || len(page.Items) != 1 || page.Items[0].ItemIndex == nil || page.Items[0].Fields["title"] != "sample" {
		t.Fatal(page)
	}
	if page := results(alice, 1, 200).Data; page.NextOffset != nil || len(page.Items) != 1 || page.Items[0].GetItemIndex() != 1 || page.Items[0].Fields["has_product"] != "false" {
		t.Fatal(page)
	}
	if page := results(running, 0, 200).Data; page.Total == nil || page.GetTotal() != 0 || page.Items == nil || len(page.Items) != 0 || page.GetStatus() != "running" || page.Partial == nil || page.GetPartial() {
		t.Fatal(page)
	}
}
