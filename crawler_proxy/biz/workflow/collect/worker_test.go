package collect

import (
	"context"
	"errors"
	"slices"
	"testing"

	d "media_harness/crawler_proxy/biz/domain/job"
)

// The fixture fails one boundary at a time. In particular a lost COMMIT
// acknowledgement differs from a rollback even though both return an error.
type fixture struct {
	Repository
	job                            d.Job
	fail                           string
	writes, runs, cleanups, checks int
	material                       []byte
	stored                         []d.Result
}

var lost = errors.New("lost acknowledgement")

func (f *fixture) WithWorker(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}
func (f *fixture) RunInTx(ctx context.Context, run func(context.Context) error) error {
	if err := run(ctx); err != nil {
		return err
	}
	if f.fail == "submit-commit" || f.fail == "admit-commit" && f.material != nil {
		return lost
	}
	return nil
}
func (f *fixture) ByRequestKey(context.Context, string, string) (d.Job, error) {
	if f.job.ID == "" {
		return d.Job{}, d.ErrNotFound
	}
	return f.job, nil
}
func (f *fixture) Create(_ context.Context, j d.Job) error { f.job = j; return nil }
func (f *fixture) ClaimInfra(context.Context) (d.Job, error) {
	f.job.Status = "running"
	return f.job, nil
}
func (f *fixture) Get(context.Context, string, string) (d.Job, error) { return f.job, nil }
func (f *fixture) LockJob(context.Context, string, string) (d.Job, error) {
	if f.fail == "stop-before-release" {
		f.job.Status = "cancelling"
	}
	return f.job, nil
}

func (f *fixture) Finish(_ context.Context, _ d.Job, status, code string, results []d.Result) error {
	f.writes++
	if f.fail == "rollback" && f.writes == 1 || f.fail == "unavailable" {
		return lost
	}
	if f.job.Status == "cancelling" {
		status = "cancelled"
	}
	f.job.Status = status
	f.stored = results
	if f.fail == "finish-commit" {
		return lost
	}
	return nil
}
func (f *fixture) Check(context.Context, string, string, string, string, bool) error {
	f.checks++
	if f.fail == "stop-after-admission" && f.material != nil {
		f.job.Status = "cancelling"
	}
	return nil
}
func (f *fixture) Release(context.Context, string, string, string, string, bool) ([]byte, error) {
	f.material = []byte("synthetic")
	return f.material, nil
}
func (*fixture) Ready() bool { return true }
func (f *fixture) Run(context.Context, d.Job, []byte) ([]d.Result, error) {
	f.runs++
	return []d.Result{{Kind: "video", Payload: "{}"}}, nil
}
func (f *fixture) Cleanup(string) error { f.cleanups++; return nil }

func TestBoundaries(t *testing.T) {
	for _, tc := range []struct {
		fail, status           string
		writes, runs, cleanups int
	}{
		{"submit-commit", "succeeded", 1, 1, 1},
		{"stop-before-release", "cancelled", 1, 0, 0},
		{"admit-commit", "failed", 1, 0, 0},
		{"stop-after-admission", "cancelled", 1, 0, 0},
		{"rollback", "succeeded", 2, 1, 1},
		{"finish-commit", "succeeded", 1, 1, 1},
		{"unavailable", "running", 3, 1, 0},
	} {
		t.Run(tc.fail, func(t *testing.T) {
			f := &fixture{fail: tc.fail}
			w := New(f, f, f, f)
			request := d.Job{OwnerID: "a", RequestKey: "once", CredentialID: "00000000-0000-4000-8000-000000000001", Platform: "dy", Operation: "detail", Params: d.Params{URLs: []string{"7704183921949315514"}}}
			j, replay, err := w.Submit(t.Context(), request)
			if err != nil || j.ID == "" || replay != (tc.fail == "submit-commit") || f.material != nil {
				t.Fatal("submission", j, err)
			}
			f.fail = tc.fail
			if f.fail == "submit-commit" {
				f.fail = ""
			}
			err = w.RunOne(t.Context())
			if (tc.fail == "unavailable") != (err != nil) || f.job.Status != tc.status || f.writes != tc.writes || f.runs != tc.runs || f.cleanups != tc.cleanups {
				t.Fatalf("outcome status=%s writes=%d executions=%d cleanup=%d err=%v", f.job.Status, f.writes, f.runs, f.cleanups, err)
			}
			if tc.status == "succeeded" && !slices.Equal(f.stored, []d.Result{{Kind: "video", Payload: "{}"}}) {
				t.Fatal("output changed")
			}
			if tc.fail == "stop-before-release" && f.material != nil || !slices.Equal(f.material, make([]byte, len(f.material))) {
				t.Fatal("unexpected release or retained material")
			}
		})
	}
}

func TestClientDisconnectDoesNotCancelAcceptedJob(t *testing.T) {
	f := &fixture{}
	w := New(f, f, f, f)
	request := d.Job{OwnerID: "a", RequestKey: "disconnect", CredentialID: "00000000-0000-4000-8000-000000000001", Platform: "dy", Operation: "detail", Params: d.Params{URLs: []string{"7704183921949315514"}}}
	client, disconnect := context.WithCancel(t.Context())
	j, _, err := w.Submit(client, request)
	disconnect()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RunOne(t.Context()); err != nil {
		t.Fatal(err)
	}
	receipt, err := w.Receipt(t.Context(), "a", request.RequestKey)
	if err != nil || receipt.ID != j.ID || receipt.Status != "succeeded" || f.runs != 1 {
		t.Fatal("lost accepted job after disconnect")
	}
}
