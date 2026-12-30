//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"media_harness/crawler_proxy/biz/dal"
	credrepo "media_harness/crawler_proxy/biz/dal/repo/credential"
	jobrepo "media_harness/crawler_proxy/biz/dal/repo/job"
	d "media_harness/crawler_proxy/biz/domain/credential"
	svc "media_harness/crawler_proxy/biz/service/credential"
	"media_harness/crawler_proxy/biz/shared/secret"
	"media_harness/crawler_proxy/biz/workflow/authorize"
)

func authorizationDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("CRAWLER_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CRAWLER_TEST_DATABASE_URL required")
	}
	base, err := dal.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := base.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	schema := "authorization_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err = base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	if err = dal.Migrate("../migrations", u.String()); err != nil {
		t.Fatal(err)
	}
	db, err := dal.Open(u.String())
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return db
}

func TestAuthorizationMigration(t *testing.T) {
	db := authorizationDB(t)
	// Round-trip 000005 in a disposable schema, independently of job migrations.
	for _, step := range []string{"down", "up"} {
		script, err := os.ReadFile("../migrations/000005_account_authorizations." + step + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Exec(string(script)).Error; err != nil {
			t.Fatal(err)
		}
		if step == "down" {
			if err = db.Exec(`INSERT INTO credentials VALUES (?, 'legacy', ?, 'dy', 'opaque', 'active', now())`, uuid.NewString(), uuid.NewString()).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	var got []byte
	if err := db.Raw("SELECT encrypted_cookie FROM credentials WHERE intent_id IS NULL").Row().Scan(&got); err != nil || string(got) != "opaque" {
		t.Fatal("legacy record changed", err)
	}
	if db.Exec("UPDATE credentials SET intent_id=?", uuid.NewString()).Error == nil {
		t.Fatal("accepted incomplete permission")
	}
	if db.Exec(`INSERT INTO account_authorizations(owner_id,device_id,platform,pending_intent_id) VALUES ('a',?,'dy',?)`, uuid.NewString(), uuid.NewString()).Error == nil {
		t.Fatal("accepted incomplete intent")
	}
}

// This fixture exists only in a tagged test. A request can select a proof
// reference but never supplies its account, scope or execution material.
type consentFixture struct {
	requests sync.Map
}

func (f *consentFixture) Prepare(_ context.Context, owner string, req d.Request, in d.Intent) error {
	f.requests.Store(in.IntentID, d.Proof{OwnerID: owner, IntentID: in.IntentID, Request: req})
	return nil
}
func (f *consentFixture) Verify(_ context.Context, owner, intent, ref string) (d.Proof, error) {
	value, ok := f.requests.Load(intent)
	if !ok {
		return d.Proof{}, d.ErrUnavailable
	}
	p := value.(d.Proof)
	p.AccountRef = "private-account-a"
	p.Material = []byte("sid=synthetic-a")
	switch ref {
	case "approved-a":
	case "approved-b":
		p.AccountRef = "private-account-b"
		p.Material = []byte("sid=synthetic-b")
	case "changed-scope":
		p.Request.Purposes = []string{"search"}
	case "changed-expiry":
		p.Request.ExpiresAt = p.Request.ExpiresAt.Add(time.Hour)
	case "changed-source":
		p.Request.BrowserID = uuid.NewString()
	default:
		return d.Proof{}, d.ErrUnavailable
	}
	return p, nil
}

func TestAuthorizationConflictingConfirmations(t *testing.T) {
	db := authorizationDB(t)
	ctx := t.Context()
	key, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "key"), true)
	if err != nil {
		t.Fatal(err)
	}
	w := authorize.New(credrepo.New(db), dal.TxRunner{DB: db}, key, &consentFixture{}, jobrepo.New(db))
	in, err := w.Begin(ctx, "a", d.Request{BrowserID: uuid.NewString(), Platform: "dy", Purposes: []string{"detail"}, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, proof := range []string{"approved-a", "approved-b"} {
		go func() { <-start; _, err := w.Confirm(ctx, "a", in.IntentID, proof); results <- err }()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, d.ErrUnavailable) {
		t.Fatal("expected one conflict", first, second)
	}
	if _, total, err := w.List(ctx, "a", 20, 0); err != nil || total != 1 {
		t.Fatal("multiple grants for one intent", err)
	}
	down, err := os.ReadFile("../migrations/000005_account_authorizations.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	if db.Exec(string(down)).Error == nil {
		t.Fatal("unsafe migration rollback accepted")
	}
}

func TestAuthorizationLifecycle(t *testing.T) {
	db := authorizationDB(t)
	ctx := t.Context()
	repo, tx := credrepo.New(db), dal.TxRunner{DB: db}
	cipher, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "key"), true)
	if err != nil {
		t.Fatal(err)
	}
	stopper := jobrepo.New(db)
	w := authorize.New(repo, tx, cipher, &consentFixture{}, stopper)
	reader := authorize.New(repo, tx, nil, nil, stopper)
	req := d.Request{BrowserID: uuid.NewString(), Platform: "dy", Purposes: []string{"detail"}, ExpiresAt: time.Now().Add(time.Hour)}
	begin := func(owner string) string {
		t.Helper()
		in, err := w.Begin(ctx, owner, req)
		if err != nil {
			t.Fatal(err)
		}
		return in.IntentID
	}
	confirm := func(owner, intent, ref string) d.Summary {
		t.Helper()
		a, err := w.Confirm(ctx, owner, intent, ref)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if _, err := reader.Begin(ctx, "a", req); !errors.Is(err, d.ErrVerifierUnavailable) {
		t.Fatal("disabled verifier accepted begin", err)
	}
	stale := begin("a")
	expired := begin("a")
	if err := db.Exec("UPDATE account_authorizations SET confirm_before=now()-interval '1 second' WHERE pending_intent_id=?", expired).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.Confirm(ctx, "a", expired, "approved-a"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("expired intent accepted", err)
	}
	in := begin("a")
	if _, err := reader.Confirm(ctx, "a", in, "approved-a"); !errors.Is(err, d.ErrVerifierUnavailable) {
		t.Fatal("disabled verifier accepted proof", err)
	}
	for _, bad := range [][3]string{
		{"a", stale, "approved-a"}, {"b", in, "approved-a"}, {"a", in, "unknown"},
		{"a", in, "changed-source"}, {"a", in, "changed-scope"}, {"a", in, "changed-expiry"},
	} {
		if _, err := w.Confirm(ctx, bad[0], bad[1], bad[2]); !errors.Is(err, d.ErrUnavailable) {
			t.Fatal("invalid proof accepted", err)
		}
	}
	var wg sync.WaitGroup
	var results [2]d.Summary
	var errs [2]error
	start := make(chan struct{})
	for i := range results {
		wg.Go(func() { <-start; results[i], errs[i] = w.Confirm(ctx, "a", in, "approved-a") })
	}
	close(start)
	wg.Wait()
	first := results[0]
	if errs[0] != nil || errs[1] != nil || first.CredentialID == "" || first.CredentialID != results[1].CredentialID {
		t.Fatal("concurrent confirm did not converge", errs)
	}
	confirmedAt := func(id string) time.Time {
		t.Helper()
		var confirmed time.Time
		if err := db.Raw("SELECT confirmed_at FROM credentials WHERE id=?", id).Row().Scan(&confirmed); err != nil || confirmed.IsZero() {
			t.Fatal("missing database confirmation time", err)
		}
		return confirmed
	}
	original := confirmedAt(first.CredentialID)
	if _, err := w.Confirm(ctx, "a", in, "approved-b"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("conflicting replay accepted", err)
	}
	other := confirm("b", begin("b"), "approved-a")
	if _, err := reader.Receipt(ctx, "b", in); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("cross-owner receipt", err)
	}
	if _, err := reader.Revoke(ctx, "b", first.CredentialID); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("cross-owner revocation", err)
	}
	if _, err := svc.New(repo, tx, cipher).Upload(ctx, "a", req.BrowserID, "dy", "legacy"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("legacy overwrite accepted", err)
	}
	if err = tx.RunInTx(ctx, func(c context.Context) error {
		if err := reader.Check(c, "a", first.CredentialID, "dy", "detail", false); err != nil {
			return err
		}
		if _, err := reader.Release(c, "a", first.CredentialID, "dy", "detail", false); !errors.Is(err, d.ErrVerifierUnavailable) {
			return errors.New("read-only material release")
		}
		if err := w.Check(c, "a", first.CredentialID, "dy", "detail", true); !errors.Is(err, d.ErrUnavailable) {
			return errors.New("comments allowed")
		}
		if err := w.Check(c, "a", other.CredentialID, "dy", "detail", false); !errors.Is(err, d.ErrNotFound) {
			return errors.New("foreign credential allowed")
		}
		plain, err := w.Release(c, "a", first.CredentialID, "dy", "detail", false)
		defer clear(plain)
		if err != nil {
			return err
		}
		if string(plain) != "sid=synthetic-a" {
			return errors.New("wrong credential released")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := reader.Accounts(ctx, "a", "dy", "detail", false)
	if err != nil || len(accounts) != 1 || accounts[0].CredentialID != first.CredentialID {
		t.Fatal("owner selection failed", err)
	}
	if a, err := reader.Accounts(ctx, "a", "dy", "search", false); err != nil || len(a) != 0 {
		t.Fatal("scope filter failed", err)
	}
	second := confirm("a", begin("a"), "approved-b")
	if second.CredentialID == first.CredentialID {
		t.Fatal("reassigned old ID")
	}
	late := begin("a")
	if old, err := reader.Revoke(ctx, "a", first.CredentialID); err != nil || old.Status != "revoked" {
		t.Fatal("old revoke changed state", err)
	}
	third := confirm("a", late, "approved-b")
	if third.CredentialID == second.CredentialID {
		t.Fatal("same-account grant reused credential")
	}
	if replay := confirm("a", in, "approved-a"); replay.CredentialID != first.CredentialID || replay.Status != "revoked" {
		t.Fatal("old proof reactivated")
	}
	if !confirmedAt(first.CredentialID).Equal(original) {
		t.Fatal("replacement or retry changed confirmation time")
	}
	thirdTime := confirmedAt(third.CredentialID)
	items, total, err := reader.List(ctx, "a", 2, 1)
	if err != nil || total != 3 || len(items) != 2 {
		t.Fatal("history pagination failed", err)
	}
	out, err := json.Marshal([]any{items, accounts, first})
	if err != nil || bytes.Contains(out, []byte("private-account")) || bytes.Contains(out, []byte("sid=")) || bytes.Contains(out, []byte("encrypted_cookie")) {
		t.Fatal("unsafe response")
	}
	waiting := begin("a")
	if got, err := reader.Invalidate(ctx, "a", third.CredentialID); err != nil || got.Status != "invalid" {
		t.Fatal("invalidate failed", err)
	}
	if !confirmedAt(third.CredentialID).Equal(thirdTime) {
		t.Fatal("termination changed confirmation time")
	}
	if _, err := w.Confirm(ctx, "a", waiting, "approved-a"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("invalidated intent accepted", err)
	}
	if err := db.Exec("UPDATE credentials SET expires_at=now()-interval '1 second' WHERE id=?", other.CredentialID).Error; err != nil {
		t.Fatal(err)
	}
	if a, err := reader.Accounts(ctx, "b", "dy", "detail", false); err != nil || len(a) != 0 {
		t.Fatal("expired account selected", err)
	}
	if err := reader.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	if a, err := reader.Receipt(ctx, "b", other.IntentID); err != nil || a.Status != "invalid" {
		t.Fatal("expiry failed", err)
	}
}

// Exercise a real failure during the last job transition. Both permission
// changes and all earlier job transitions must roll back in the same tx.
func TestAuthorizationStopRollback(t *testing.T) {
	db := authorizationDB(t)
	ctx := t.Context()
	key, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "key"), true)
	if err != nil {
		t.Fatal(err)
	}
	w := authorize.New(credrepo.New(db), dal.TxRunner{DB: db}, key, &consentFixture{}, jobrepo.New(db))
	req := d.Request{BrowserID: uuid.NewString(), Platform: "dy", Purposes: []string{"detail", "comments"}, ExpiresAt: time.Now().Add(time.Hour)}
	in, err := w.Begin(ctx, "a", req)
	if err != nil {
		t.Fatal(err)
	}
	first, err := w.Confirm(ctx, "a", in.IntentID, "approved-a")
	if err != nil {
		t.Fatal(err)
	}
	next, err := w.Begin(ctx, "a", req)
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"queued", "running", "succeeded"} {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		if err := db.Exec(`INSERT INTO jobs(id,owner_id,credential_id,platform,operation,params,status,created_at)
			VALUES (?,'a',?,'dy','detail','{}',?,now())`, id, first.CredentialID, status).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec(`CREATE FUNCTION fail_stop() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic rollback'; END $$;
		CREATE TRIGGER fail_stop AFTER UPDATE ON jobs FOR EACH ROW
		WHEN (NEW.status='cancelling') EXECUTE FUNCTION fail_stop();`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.Confirm(ctx, "a", next.IntentID, "approved-b"); err == nil {
		t.Fatal("unexpected replacement")
	}
	if _, err := w.Revoke(ctx, "a", first.CredentialID); err == nil {
		t.Fatal("unexpected revocation")
	}
	assertState := func(status, jobs string) {
		t.Helper()
		a, err := w.Receipt(ctx, "a", in.IntentID)
		if err != nil || a.Status != status {
			t.Fatal("credential status mismatch", err)
		}
		var states string
		if err := db.Raw("SELECT string_agg(status,',' ORDER BY id) FROM jobs").Row().Scan(&states); err != nil || states != jobs {
			t.Fatal("job state mismatch", states, err)
		}
	}
	assertState("active", "queued,running,succeeded")
	if _, err := w.Receipt(ctx, "a", next.IntentID); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("uncommitted receipt visible", err)
	}
	if err := db.Exec("DROP TRIGGER fail_stop ON jobs").Error; err != nil {
		t.Fatal(err)
	}
	second, err := w.Confirm(ctx, "a", next.IntentID, "approved-b")
	if err != nil || second.CredentialID == first.CredentialID || second.Stopping < 1 {
		t.Fatal("retry failed", err)
	}
	assertState("revoked", "cancelled,cancelling,succeeded")
	if a, err := w.Revoke(ctx, "a", second.CredentialID); err != nil || a.Status != "revoked" {
		t.Fatal("revoke failed", err)
	}
}

func TestLegacyCredentialBeforeAuthorizationMigration(t *testing.T) {
	db := authorizationDB(t)
	apply := func(name string) {
		t.Helper()
		script, err := os.ReadFile("../migrations/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Exec(string(script)).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Recreate the 000004 schema in this test's disposable search_path.
	apply("000007_authorization_confirmed_at.down")
	apply("000006_job_request_keys.down")
	apply("000005_account_authorizations.down")
	ctx := t.Context()
	key, err := secret.LoadCookieCipher(filepath.Join(t.TempDir(), "key"), true)
	if err != nil {
		t.Fatal(err)
	}
	browser := uuid.NewString()
	repo := credrepo.New(db)
	tx := dal.TxRunner{DB: db}
	legacy := svc.New(repo, tx, key)
	upload := func(cookie string) string {
		t.Helper()
		v, err := legacy.Upload(ctx, "a", browser, "dy", cookie)
		if err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	first := upload("first")
	if upload("second") != first {
		t.Fatal("legacy sync changed reference")
	}
	if rows, err := legacy.List(ctx, "a"); err != nil || len(rows) != 1 || rows[0].ID != first || len(rows[0].EncryptedCookie) != 0 {
		t.Fatal("legacy metadata query", err)
	}
	if rows, err := legacy.List(ctx, "b"); err != nil || len(rows) != 0 {
		t.Fatal("cross-owner list", err)
	}
	if raw, err := legacy.ResolveForExecution(ctx, "a", first, "dy"); err != nil || string(raw) != "second" {
		t.Fatal("legacy execution unavailable", err)
	}
	if err := legacy.Revoke(ctx, "a", first); err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.ResolveForExecution(ctx, "a", first, "dy"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("revocation ignored", err)
	}
	second := upload("third")
	if second == first {
		t.Fatal("reused revoked credential")
	}

	// The same repository must observe an upgrade without a process restart.
	apply("000005_account_authorizations.up")
	apply("000006_job_request_keys.up")
	apply("000007_authorization_confirmed_at.up")
	if raw, err := legacy.ResolveForExecution(ctx, "a", second, "dy"); err != nil || string(raw) != "third" {
		t.Fatal("upgrade broke legacy execution", err)
	}
	if err := legacy.Revoke(ctx, "a", second); err != nil {
		t.Fatal(err)
	}
	w := authorize.New(repo, tx, key, &consentFixture{}, jobrepo.New(db))
	in, err := w.Begin(ctx, "a", d.Request{BrowserID: browser, Platform: "dy", Purposes: []string{"detail"}, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	infra, err := w.Confirm(ctx, "a", in.IntentID, "approved-a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Upload(ctx, "a", browser, "dy", "other"); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("legacy overwrote authorization", err)
	}
	if err := legacy.Revoke(ctx, "a", infra.CredentialID); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("legacy revoked authorization", err)
	}
	if _, err := legacy.ResolveForExecution(ctx, "a", infra.CredentialID, "dy"); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("legacy resolved authorization", err)
	}
	if rows, err := legacy.List(ctx, "a"); err != nil || len(rows) != 2 {
		t.Fatal("legacy list leaked authorization", err)
	}
}
