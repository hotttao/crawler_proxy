//go:build e2e

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	cred "media_harness/crawler_proxy/biz/domain/credential"
	job "media_harness/crawler_proxy/biz/domain/job"
	"media_harness/crawler_proxy/biz/shared/secret"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

// Test-only provider. Neither the proof nor material is configurable in the
// binary. The panel only sees a reference to an independent consent decision.
type proofStore map[string]cred.Proof

func (v proofStore) Prepare(_ context.Context, owner string, r cred.Request, i cred.Intent) error {
	v[i.IntentID] = cred.Proof{OwnerID: owner, IntentID: i.IntentID, Request: r}
	return nil
}
func (v proofStore) Verify(_ context.Context, owner, intent, ref string) (cred.Proof, error) {
	p, ok := v[intent]
	if !ok || owner != p.OwnerID || ref != "proof-"+intent {
		return cred.Proof{}, cred.ErrUnavailable
	}
	p.AccountRef = "private-" + intent
	p.Material = []byte("synthetic-" + intent)
	return p, nil
}

type waitingEngine struct {
	started chan string
	calls   atomic.Int32
}

func (e *waitingEngine) Ready() bool { return true }
func (e *waitingEngine) Run(ctx context.Context, j job.Job, material []byte) ([]job.Result, error) {
	e.calls.Add(1)
	e.started <- string(material)
	<-ctx.Done()
	return []job.Result{{Kind: "douyin_aweme", Payload: `{"title":"partial","cookie":"synthetic-secret"}`}}, ctx.Err()
}

func TestInfraLifecycle(t *testing.T) {
	db := panelDatabase(t)
	key, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "fixture.key"), true)
	if err != nil {
		t.Fatal(err)
	}
	runner := &waitingEngine{started: make(chan string, 2)}
	api, worker := services(db, true, key, proofStore{}, runner)
	f := newServices(t, api)
	readonly, _ := services(db, false, nil, nil, nil)
	readPanel := newServices(t, readonly)
	for _, op := range []string{"submit_crawl_jobs", "cancel_crawl_jobs", "begin_crawl_authorization", "confirm_crawl_authorization", "revoke_crawl_authorization"} {
		readPanel.call(t, "POST", "/v1/catalog", readPanel.bearer(t, "alice", "/v1/catalog", op), fmt.Sprintf(`{"operation":%q,"arguments":{}}`, op), 403)
	}
	command := func(owner, op, args string, expected int) *pb.CatalogData {
		t.Helper()
		token := f.bearer(t, owner, "/v1/catalog", op)
		body := fmt.Sprintf(`{"operation":%q,"arguments":%s}`, op, args)
		raw := f.call(t, "POST", "/v1/catalog", token, body, expected)
		for _, forbidden := range []string{"synthetic-", "private-", "account_ref", "encrypted_cookie", "proof-", "payload", "cookie"} {
			if strings.Contains(raw, forbidden) {
				t.Fatal("private field in reply")
			}
		}
		var reply pb.CatalogResponse
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		if expected < 300 && reply.Data == nil || expected >= 400 && reply.Error == nil {
			t.Fatal(raw)
		}
		return reply.Data
	}
	browser := uuid.NewString()
	grant := func() (string, string) {
		t.Helper()
		begin := command("alice", "begin_crawl_authorization", fmt.Sprintf(`{"platform":"dy","browser_id":%q,"purposes":["detail"],"expires_at":%q}`, browser, time.Now().UTC().Add(time.Hour).Format(time.RFC3339)), 200)
		first := begin.GetIntentId()
		result := command("alice", "confirm_crawl_authorization", fmt.Sprintf(`{"intent_id":%q,"proof_ref":"proof-%s"}`, first, first), 200)
		id := result.GetAuthorization().GetCredentialId()
		if id == "" || result.Authorization.Status != "active" {
			t.Fatal("missing consent receipt")
		}
		lookup := fmt.Sprintf(`{"intent_id":%q}`, first)
		command("bob", "get_crawl_authorization", lookup, 404)
		if got := command("alice", "get_crawl_authorization", lookup, 200); got.Authorization.CredentialId != id {
			t.Fatal("lost receipt")
		}
		return id, first
	}
	const submit = "submit_crawl_jobs"
	const receipt = "get_crawl_submission"
	const revoke = "revoke_crawl_authorization"
	const cancel = "cancel_crawl_jobs"
	item := func(id, key string) string {
		return fmt.Sprintf(`{"credential_id":%q,"request_key":%q,"platform":"dy","operation":"detail","params":{"urls":["7704183921949315514"]}}`, id, key)
	}
	batch := func(items ...string) string { return `{"items":[` + strings.Join(items, ",") + "]}" }
	ref := func(id string) string { return fmt.Sprintf(`{"credential_id":%q}`, id) }
	first, _ := grant()
	old := item(first, "order-1")
	command("alice", submit, batch(old, old), 422)
	command("alice", submit, batch(old, strings.Replace(item(first, "bad"), `"urls"`, `"user":"bob","urls"`, 1)), 422)
	command("alice", submit, batch(old, strings.Replace(item(first, "bad"), `"urls"`, `"max_items":0,"urls"`, 1)), 422)
	command("alice", receipt, `{"request_key":"order-1"}`, 404)
	res := command("alice", submit, batch(old), 202).Items[0].Data
	if res.GetReplayed() || res.JobId == "" {
		t.Fatal("expected first submission")
	}
	command("bob", receipt, `{"request_key":"order-1"}`, 404)
	command("bob", revoke, ref(first), 404)
	mixed := command("alice", submit, batch(old, item(uuid.NewString(), "unknown")), 200)
	if len(mixed.Items) != 2 || !mixed.Items[0].Data.GetReplayed() || mixed.Items[0].Data.JobId != res.JobId || mixed.Items[1].Error == nil {
		t.Fatal("unexpected mixed result")
	}
	next, intent := grant()
	if next == first {
		t.Fatal("authorization reused after switch")
	}
	command("alice", submit, batch(item(next, "order-1")), 409)
	if got := command("alice", receipt, `{"request_key":"order-1"}`, 200).Submission; got.Status != "cancelled" || got.JobId != res.JobId {
		t.Fatal("queued job followed replacement account")
	}
	if err := worker.RunOne(t.Context()); !errors.Is(err, job.ErrNotFound) || runner.calls.Load() != 0 {
		t.Fatalf("superseded authorization executed: %v", err)
	}
	command("alice", submit, batch(item(first, "stale")), 409)
	active := command("alice", submit, batch(item(next, "order-2")), 202).Items[0].Data.JobId
	third := command("alice", submit, batch(item(next, "order-3")), 202).Items[0].Data.JobId
	command("alice", cancel, fmt.Sprintf(`{"job_ids":[%q,%q]}`, third, strings.ToUpper(third)), 422)
	command("bob", cancel, fmt.Sprintf(`{"job_ids":[%q]}`, third), 404)
	if got := command("alice", cancel, fmt.Sprintf(`{"job_ids":[%q]}`, third), 200); got.Items[0].Data.Status != "cancelled" {
		t.Fatal("failed queued cancellation")
	}

	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- worker.RunOne(ctx) }()
	select {
	case material := <-runner.started:
		if material != "synthetic-"+intent {
			t.Fatal("worker received a different account")
		}
	case err := <-done:
		t.Fatalf("worker exited before admission: %v", err)
	case <-ctx.Done():
		t.Fatal("admission timeout")
	}
	if got := command("alice", revoke, ref(next), 200); got.Authorization.GetStopping() != 1 {
		t.Fatal("missing stop marker")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("worker ignored revocation")
	}
	args := fmt.Sprintf(`{"job_id":%q}`, active)
	got := command("alice", "list_crawl_results", args, 200)
	if got.GetStatus() != "cancelled" || !got.GetPartial() || got.GetTotal() != 1 || runner.calls.Load() != 1 {
		t.Fatalf("bad cancellation status: %v", got)
	}
	command("bob", "list_crawl_results", args, 404)
	var stored string
	if err := db.Raw("SELECT payload::text FROM job_results WHERE job_id = ?", active).Row().Scan(&stored); err != nil || strings.Contains(stored, "synthetic-") || strings.Contains(stored, "cookie") {
		t.Fatal("unapproved fields persisted", err)
	}
	worker.Pause()
	command("alice", submit, batch(item(next, "paused")), 503)
	command("alice", receipt, `{"request_key":"order-2"}`, 200)
	if response := command("alice", "list_crawl_capabilities", "{}", 200); response.GetReady() {
		t.Fatal("advertised paused execution")
	}
	if got := command("alice", "list_crawl_accounts", `{"platform":"dy","operation":"detail"}`, 200); len(got.Items) != 0 {
		t.Fatal("revoked account remains usable")
	}
	if got := command("alice", "list_crawl_authorizations", `{"limit":1}`, 200); got.GetTotal() != 2 || got.GetNextOffset() != 1 {
		t.Fatal("authorization history lost")
	}
}
