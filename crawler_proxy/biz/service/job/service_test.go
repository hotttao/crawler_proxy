package job

import (
	"context"
	"errors"
	"maps"
	"testing"

	d "media_harness/crawler_proxy/biz/domain/job"
)

func TestInvalidQueriesDoNotReachStorage(t *testing.T) {
	s := New(nil)
	ctx := t.Context()
	for _, status := range []string{"unknown", "Succeeded", " queued", "canceled"} {
		if _, _, err := s.List(ctx, "a", status, 1, 0); !errors.Is(err, d.ErrInvalidStatus) {
			t.Errorf("status %q accepted: %v", status, err)
		}
	}
	if _, _, err := s.List(ctx, "", "", 1, 0); !errors.Is(err, d.ErrNotFound) {
		t.Errorf("missing owner on list: %v", err)
	}
	if _, err := s.Get(ctx, " ", "j"); !errors.Is(err, d.ErrNotFound) {
		t.Errorf("missing owner on get: %v", err)
	}
	if _, _, _, err := s.Results(ctx, "", "j", 1, 0); !errors.Is(err, d.ErrNotFound) {
		t.Errorf("missing owner on results: %v", err)
	}
}

type queryReader struct{}

func (queryReader) ListByStatus(_ context.Context, owner, status string, limit, offset int) ([]d.Job, int, error) {
	if owner != "a" || limit != 3 || offset != 2 {
		return nil, 0, errors.New("wrong scope or page")
	}
	return []d.Job{{OwnerID: owner, Status: status}}, 8, nil
}

func (queryReader) Get(_ context.Context, owner, id string) (d.Job, error) {
	if owner != "a" || id != "j" {
		return d.Job{}, d.ErrNotFound
	}
	return d.Job{OwnerID: owner, ID: id}, nil
}

func TestQueriesPreserveScopeAndFilter(t *testing.T) {
	s := New(queryReader{})
	for _, status := range []string{"", "queued", "running", "cancelling", "succeeded", "failed", "cancelled", "interrupted"} {
		items, total, err := s.List(t.Context(), "a", status, 3, 2)
		if err != nil || total != 8 || len(items) != 1 || items[0].Status != status {
			t.Errorf("unexpected page for %q: %+v, %d, %v", status, items, total, err)
		}
	}
	if job, err := s.Get(t.Context(), "a", "j"); err != nil || job.ID != "j" {
		t.Errorf("own job: %+v %v", job, err)
	}
	if _, err := s.Get(t.Context(), "b", "j"); !errors.Is(err, d.ErrNotFound) {
		t.Errorf("foreign job: %v", err)
	}
}

func (queryReader) ResultsWithJob(_ context.Context, owner, id string, limit, offset int) (d.Job, []d.Result, int, error) {
	if owner != "a" || id != "j" {
		return d.Job{}, nil, 0, d.ErrNotFound
	}
	job := d.Job{OwnerID: "a", ID: id, Platform: "dy", Status: "failed", Partial: true}
	if limit != 1 || offset != 1 {
		return d.Job{}, nil, 0, errors.New("unexpected page")
	}
	return job, []d.Result{{ItemIndex: 7, Kind: "douyin_aweme", Payload: `{
		"platform":"fake","aweme_id":"7704183921949315514","title":"样例",
		"observed_at":"2026-12-29T09:10:11+08:00","author_id":"private",
		"cookie":"private","log":"/tmp/output","url":"https://example.invalid/?secret",
		"products":[{"title":"private"}],"has_product":false
	}`}}, 3, nil
}

func TestResultsRetainStoredIndexAndApprovedFields(t *testing.T) {
	s := New(queryReader{})
	job, items, total, err := s.Results(t.Context(), "a", "j", 1, 1)
	if err != nil || job.Status != "failed" || !job.Partial || total != 3 || len(items) != 1 {
		t.Fatalf("unexpected result page: %v %+v %d %d", err, job, total, len(items))
	}
	want := map[string]string{
		"platform": "dy", "aweme_id": "7704183921949315514",
		"title": "样例", "observed_at": "2026-12-29T01:10:11Z",
	}
	if items[0].ItemIndex != 7 || items[0].Kind != "douyin_aweme" || !maps.Equal(items[0].Fields, want) {
		t.Fatalf("unexpected projection: %+v", items[0])
	}
	for _, query := range [][2]string{{"b", "j"}, {"a", "missing"}} {
		job, items, total, err = s.Results(t.Context(), query[0], query[1], 1, 1)
		if !errors.Is(err, d.ErrNotFound) || job.ID != "" || items != nil || total != 0 {
			t.Errorf("unavailable job exposed data: %+v, %+v, %d, %v", job, items, total, err)
		}
	}
}

func TestProductObservationsRequireExplicitEvidence(t *testing.T) {
	for _, tc := range []struct{ name, payload, flag string }{
		{"absent", `{}`, ""},
		{"missing list", `{"has_product":false}`, ""},
		{"null list", `{"has_product":false,"products":null}`, ""},
		{"missing flag", `{"products":[]}`, ""},
		{"inconsistent", `{"has_product":true,"products":[]}`, ""},
		{"malformed", `{"has_product":false,"products":"[]"}`, ""},
		{"malformed product", `{"has_product":true,"products":[null]}`, ""},
		{"none", `{"has_product":false,"products":[],"title":"private"}`, "false"},
		{"present", `{"has_product":true,"products":[{"product_id":"p","price_raw":0,"image_urls":["private"]}]}`, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := project("dy", d.Result{Kind: "douyin_products", Payload: tc.payload})
			want := map[string]string{"platform": "dy"}
			if tc.flag != "" {
				want["has_product"] = tc.flag
			}
			if item.Kind != "douyin_products" || !maps.Equal(item.Fields, want) {
				t.Errorf("unexpected observation: %+v", item)
			}
		})
	}
}

func TestProjectionRejectsUnreviewedKindsAndNonTextFields(t *testing.T) {
	for _, tc := range []struct{ platform, kind string }{
		{"dy", "douyin_aweme_comment"}, {"dy", "/tmp/private"}, {"xhs", "douyin_aweme"},
	} {
		item := project(tc.platform, d.Result{ItemIndex: 3, Kind: tc.kind, Payload: `{"title":"private"}`})
		if item.ItemIndex != 3 || item.Kind != "unknown" || len(item.Fields) != 0 {
			t.Errorf("unreviewed result disclosed: %+v", item)
		}
	}
	for _, payload := range []string{
		`{"Title":"private","title":{"url":"private"},"aweme_id":["private"],"observed_at":"private"}`,
		`{"title":"https://example.invalid/private","aweme_id":"/tmp/private"}`,
		`{"title":"/tmp/private"}`,
		`{"title":"private"`,
	} {
		item := project("dy", d.Result{Kind: "video", Payload: payload})
		if !maps.Equal(item.Fields, map[string]string{"platform": "dy"}) {
			t.Errorf("unexpected projection: %+v", item)
		}
	}
}
