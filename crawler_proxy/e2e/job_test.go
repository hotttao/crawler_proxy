//go:build e2e

package e2e

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"media_harness/crawler_proxy/biz/dal"
	jobrepo "media_harness/crawler_proxy/biz/dal/repo/job"
	cred "media_harness/crawler_proxy/biz/domain/credential"
	d "media_harness/crawler_proxy/biz/domain/job"
	"media_harness/crawler_proxy/biz/workflow/collect"
)

type jobGrant struct {
	expired  atomic.Bool
	releases atomic.Int32
}

func (g *jobGrant) Check(_ context.Context, owner, id, platform, operation string, comments bool) error {
	if g.expired.Load() || platform != "dy" || operation != "detail" || comments {
		return cred.ErrUnavailable
	}
	return nil
}

func (g *jobGrant) Release(ctx context.Context, owner, id, platform, operation string, comments bool) ([]byte, error) {
	if err := g.Check(ctx, owner, id, platform, operation, comments); err != nil {
		return nil, err
	}
	g.releases.Add(1)
	return []byte("synthetic-" + id), nil
}

type jobEngine struct {
	calls, cleaned atomic.Int32
	started        chan struct{}
	recoveryErr    error
}

func (*jobEngine) Ready() bool                           { return true }
func (e *jobEngine) CheckRecovery(context.Context) error { return e.recoveryErr }
func (e *jobEngine) Cleanup(string) error                { e.cleaned.Add(1); return nil }
func (e *jobEngine) Run(ctx context.Context, j d.Job, material []byte) ([]d.Result, error) {
	e.calls.Add(1)
	if string(material) != "synthetic-"+j.CredentialID {
		return nil, errors.New("unexpected grant")
	}
	if e.started != nil {
		close(e.started)
		<-ctx.Done()
	}
	return []d.Result{{Kind: "douyin_aweme", Payload: `{"title":"synthetic"}`}}, ctx.Err()
}

func submittedJob(key string) d.Job {
	return d.Job{OwnerID: "a", CredentialID: uuid.NewString(), RequestKey: key, Platform: "dy", Operation: "detail", Params: d.Params{URLs: []string{"7704183921949315514"}}}
}

func TestJobMigration(t *testing.T) {
	db := authorizationDB(t)
	legacy := jobrepo.NewLegacy(db)
	ctx := t.Context()
	down, err := os.ReadFile("../migrations/000006_job_request_keys.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile("../migrations/000006_job_request_keys.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(string(down)).Error; err != nil {
		t.Fatal(err)
	}
	j := submittedJob("")
	j.ID = uuid.NewString()
	if err := legacy.Create(ctx, j); err != nil {
		t.Fatal(err)
	}
	if got, err := legacy.Get(ctx, j.OwnerID, j.ID); err != nil || got.Status != "queued" {
		t.Fatal("legacy read", got, err)
	}
	if err := db.Exec(string(up)).Error; err != nil {
		t.Fatal(err)
	}
	repo := jobrepo.New(db)
	if got, err := repo.Get(ctx, j.OwnerID, j.ID); err != nil || got.RequestKey != "" {
		t.Fatal("upgraded legacy job", got, err)
	}
	if _, err := repo.ClaimInfra(ctx); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("claimed legacy job", err)
	}
	if _, err := legacy.Claim(ctx); err != nil {
		t.Fatal(err)
	}
	j.ID = uuid.NewString()
	j.RequestKey = "new"
	if err := repo.Create(ctx, j); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(string(down)).Error; err == nil {
		t.Fatal("dropped submission receipts")
	}
	if _, err := legacy.Claim(ctx); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("legacy claimed keyed job", err)
	}
	if _, err := legacy.Cancel(ctx, "a", j.ID); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("legacy cancelled keyed job", err)
	}
	if _, total, err := legacy.List(ctx, "a", 20, 0); err != nil || total != 1 {
		t.Fatal("legacy list scope", total, err)
	}
}

func TestJobConcurrentSubmissions(t *testing.T) {
	db := authorizationDB(t)
	repo := jobrepo.New(db)
	g := new(jobGrant)
	w := collect.New(repo, dal.TxRunner{DB: db}, g, new(jobEngine))
	ctx := t.Context()
	j := submittedJob("once")
	type receipt struct {
		job    d.Job
		replay bool
		err    error
	}
	const n = 8
	done := make(chan receipt, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func() {
			<-start
			job, replay, err := w.Submit(ctx, j)
			done <- receipt{job, replay, err}
		}()
	}
	close(start)
	var first string
	var created int
	for range n {
		r := <-done
		if r.err != nil || r.job.ID == "" || first != "" && first != r.job.ID {
			t.Fatalf("divergent receipts %+v", r)
		}
		first = r.job.ID
		if !r.replay {
			created++
		}
	}
	if created != 1 || g.releases.Load() != 0 {
		t.Fatal("duplicate submit or premature release", created)
	}
	if _, err := w.Receipt(ctx, "b", j.RequestKey); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("foreign receipt", err)
	}
	if _, err := w.Cancel(ctx, "b", first); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("foreign cancellation", err)
	}
	b := j
	b.OwnerID = "b"
	b.CredentialID = uuid.NewString()
	if got, replay, err := w.Submit(ctx, b); err != nil || replay || got.ID == first {
		t.Fatal("foreign key collision", err)
	}
	if got, err := w.Cancel(ctx, "a", first); err != nil || got.Status != "cancelled" || got.FinishedAt == nil {
		t.Fatal("queue cancellation", got, err)
	}
	g.expired.Store(true)
	j.Params.MaxItems = 20
	if got, replay, err := w.Submit(ctx, j); err != nil || !replay || got.ID != first || got.Status != "cancelled" {
		t.Fatal("lost response retry", got, err)
	}
	j.CredentialID = uuid.NewString()
	if _, _, err := w.Submit(ctx, j); !errors.Is(err, d.ErrConflict) {
		t.Fatal("same key changed grant", err)
	}
}

func TestJobAtomicCompletion(t *testing.T) {
	db := authorizationDB(t)
	repo := jobrepo.New(db)
	w := collect.New(repo, dal.TxRunner{DB: db}, new(jobGrant), new(jobEngine))
	ctx := t.Context()
	if _, _, err := w.Submit(ctx, submittedJob("partial")); err != nil {
		t.Fatal(err)
	}
	j, err := repo.ClaimInfra(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ClaimInfra(ctx); !errors.Is(err, d.ErrNotFound) {
		t.Fatal("duplicate claim", err)
	}
	items := []d.Result{{Kind: "video", Payload: "{}"}, {Kind: "video", Payload: "{"}}
	if err := repo.Finish(ctx, j, "succeeded", "", items); err == nil {
		t.Fatal("accepted invalid result")
	}
	if got, _, total, err := repo.ResultsWithJob(ctx, j.OwnerID, j.ID, 20, 0); err != nil || got.Status != "running" || total != 0 {
		t.Fatal("partial commit", got, total, err)
	}
	if got, err := w.Cancel(ctx, "a", j.ID); err != nil || got.Status != "cancelling" {
		t.Fatal("stopping", got, err)
	}
	for range 2 {
		if err := repo.Finish(ctx, j, "succeeded", "", items[:1]); err != nil {
			t.Fatal(err)
		}
	}
	if got, _, total, err := repo.ResultsWithJob(ctx, j.OwnerID, j.ID, 20, 0); err != nil || got.Status != "cancelled" || !got.Partial || total != 1 {
		t.Fatal("late completion", got, total, err)
	}
}

func TestJobMonitorAndRecovery(t *testing.T) {
	db := authorizationDB(t)
	repo := jobrepo.New(db)
	engine := &jobEngine{started: make(chan struct{})}
	g := new(jobGrant)
	w := collect.New(repo, dal.TxRunner{DB: db}, g, engine)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	j, _, err := w.Submit(ctx, submittedJob("stop"))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- w.RunOne(ctx) }()
	select {
	case err := <-done:
		t.Fatal("worker exited before starting", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case <-engine.started:
	}
	if err := w.RunOne(ctx); !errors.Is(err, d.ErrWorkerBusy) {
		t.Fatal("two workers", err)
	}
	if _, err := w.Cancel(ctx, "a", j.ID); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := w.Receipt(ctx, "a", "stop"); err != nil || got.Status != "cancelled" || !got.Partial || engine.cleaned.Load() != 1 {
		t.Fatal("monitor", got, err)
	}
	if _, _, err := w.Submit(ctx, submittedJob("expired")); err != nil {
		t.Fatal(err)
	}
	g.expired.Store(true)
	if err := w.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Receipt(ctx, "a", "expired"); err != nil || got.Status != "failed" || g.releases.Load() != 1 || engine.calls.Load() != 1 {
		t.Fatal("expired admission", got, err)
	}
	g.expired.Store(false)
	if _, _, err := w.Submit(ctx, submittedJob("restart")); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ClaimInfra(ctx); err != nil {
		t.Fatal(err)
	}
	engine.recoveryErr = errors.New("old process still running")
	if err := w.Run(ctx); !errors.Is(err, engine.recoveryErr) {
		t.Fatal("unsafe recovery", err)
	}
	if got, err := w.Receipt(ctx, "a", "restart"); err != nil || got.Status != "running" {
		t.Fatal("premature recovery", got, err)
	}
	engine.recoveryErr = nil
	recoveryCtx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { done <- w.Run(recoveryCtx) }()
	for {
		got, err := w.Receipt(ctx, "a", "restart")
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == "interrupted" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if err := <-done; err != nil || engine.calls.Load() != 1 {
		t.Fatal("replayed external action", err)
	}
}
