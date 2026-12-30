package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	d "media_harness/crawler_proxy/biz/domain/credential"
	panel "media_harness/crawler_proxy/biz/handler/infra"
	svc "media_harness/crawler_proxy/biz/service/credential"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

const (
	siteList    = "list_crawl_site_statuses"
	siteReceipt = "get_crawl_site_receipt"
	catalogPath = "/v1/catalog"
)

func (f panelFixture) bridgeBearer(t *testing.T, owner, browser, operation string, platforms []string, overrides jwt.MapClaims) string {
	t.Helper()
	now := time.Now().Unix()
	g := jwt.MapClaims{
		"iss": "https://issuer.test", "aud": "service:media-crawler", "sub": owner, "purpose": "service",
		"source": "bridge", "actor": "control_plane", "workspace_id": "demo", "method": "POST", "path": catalogPath,
		"browser_id": browser, "binding_version": 1, "platforms": platforms, "operations": []string{operation},
		"iat": now, "exp": now + 60, "jti": uuid.NewString(), "policy_revision": "p1", "correlation_id": "site-query",
	}
	for k, v := range overrides {
		g[k] = v
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, g)
	token.Header["kid"] = "test"
	s, err := token.SignedString(f.key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

type siteStore func(d.SiteQuery) (d.SiteSnapshot, error)

func (fn siteStore) SiteSnapshot(_ context.Context, q d.SiteQuery) (d.SiteSnapshot, error) {
	return fn(q)
}

func TestBridgeGrantAndArguments(t *testing.T) {
	browser := uuid.NewString()
	var calls int
	reader := siteStore(func(q d.SiteQuery) (d.SiteSnapshot, error) {
		calls++
		if q.OwnerID != "alice" || q.BrowserID != browser {
			t.Fatal("untrusted subject")
		}
		return d.SiteSnapshot{}, errors.New("private database failure")
	})
	api := panel.Services{Sites: svc.NewSites(reader), Manage: true, Enrollment: true, Execution: true}
	off := newServices(t, api)
	dy := []string{"dy"}
	const list = `{"operation":"list_crawl_site_statuses","arguments":{"platforms":["dy"]}}`
	off.call(t, "POST", catalogPath, off.bridgeBearer(t, "alice", browser, siteList, dy, nil), list, 403)
	api.Bridge = true
	f := newServices(t, api)
	token := func(op string, overrides jwt.MapClaims) string {
		return f.bridgeBearer(t, "alice", browser, op, dy, overrides)
	}
	call := func(auth, body string, want int) string {
		t.Helper()
		return f.call(t, "POST", catalogPath, auth, body, want)
	}
	call(f.bearer(t, "alice", catalogPath, siteList), list, 403)
	call(f.bearer(t, "alice", catalogPath, siteReceipt), `{"operation":"get_crawl_site_receipt","arguments":{}}`, 403)
	call(f.bearer(t, "alice", "/mcp", siteList), list, 401)
	for _, change := range []jwt.MapClaims{
		{"browser_id": nil}, {"browser_id": uuid.Nil.String()}, {"browser_id": "bad"}, {"binding_version": 0}, {"binding_version": -1}, {"binding_version": "1"},
		{"platforms": nil}, {"platforms": []string{"dy", "dy"}}, {"platforms": []string{"other"}}, {"actor": "agent_gateway"},
		{"session_id": "s"}, {"client_id": "app"}, {"managed_agent": "a"}, {"workspace_id": ""},
	} {
		call(token(siteList, change), list, 401)
	}
	for _, path := range []string{"/mcp", "/v1/me"} {
		method := "POST"
		if path == "/v1/me" {
			method = "GET"
		}
		f.call(t, method, path, token(siteList, jwt.MapClaims{"path": path, "method": method}), "", 403)
	}
	call(token(siteList, jwt.MapClaims{"operations": []string{siteList, siteReceipt}}), list, 403)
	call(token(siteReceipt, jwt.MapClaims{"platforms": []string{"dy", "xhs"}}), list, 403)
	call(token(siteReceipt, nil), fmt.Sprintf(`{"operation":%q,"arguments":{"platform":"xhs","intent_id":%q}}`, siteReceipt, uuid.NewString()), 403)
	for _, op := range []string{"list_crawl_capabilities", "list_crawl_authorizations", "list_crawl_jobs", "list_crawl_results", "revoke_crawl_authorization", "begin_crawl_authorization", "confirm_crawl_authorization", "submit_crawl_jobs"} {
		body := fmt.Sprintf(`{"operation":%q,"arguments":{}}`, op)
		call(token(op, nil), body, 403)
		call(token(siteList, nil), body, 403)
	}
	auth := token(siteList, nil)
	for _, args := range []string{`{}`, `{"platforms":[]}`, `{"platforms":null}`, `{"platforms":["dy","dy"]}`, `{"platforms":["unknown"]}`, `{"platforms":["dy"],"platforms":["dy"]}`, `{"platforms":["dy"],"browser_id":"other"}`, `{"platforms":["dy"],"limit":1}`} {
		call(auth, fmt.Sprintf(`{"operation":%q,"arguments":%s}`, siteList, args), 422)
	}
	call(auth, strings.Replace(list, `"dy"`, `"xhs"`, 1), 403)
	call(f.bridgeBearer(t, "alice", browser, siteList, []string{"xhs", "dy"}, nil), list, 403)
	call(f.bridgeBearer(t, "alice", browser, siteList, []string{"xhs", "dy"}, nil), strings.Replace(list, `"dy"`, `"dy","ks"`, 1), 403)
	for _, args := range []string{`{}`, `{"platform":"dy"}`, `{"platform":"dy","intent_id":"bad"}`, `{"platform":"dy","intent_id":"` + browser + `","credential_id":""}`, `{"platform":"dy","credential_id":"` + browser + `","proof_ref":"private"}`} {
		call(token(siteReceipt, nil), fmt.Sprintf(`{"operation":%q,"arguments":%s}`, siteReceipt, args), 422)
	}
	if calls != 0 {
		t.Fatal("unexpected database access")
	}
	got := call(auth, list, 503)
	var result pb.CatalogResponse
	if json.Unmarshal([]byte(got), &result) != nil || result.Data != nil || !result.Error.GetRetryable() || strings.Contains(got, "private") || calls != 1 {
		t.Fatal(got)
	}
}

func TestBridgePartialObservation(t *testing.T) {
	asOf := time.Date(2026, 12, 30, 12, 0, 0, 1000, time.UTC)
	reader := siteStore(func(q d.SiteQuery) (d.SiteSnapshot, error) {
		// Never substitute "none" when a row cannot establish its own scope.
		invalid := d.Receipt{
			Account:  d.Account{Platform: "xhs", CredentialID: uuid.NewString(), ExpiresAt: asOf.Add(time.Hour)},
			IntentID: uuid.NewString(), Status: "active", Purposes: []string{"detail", "detail"},
		}
		return d.SiteSnapshot{AsOf: asOf, History: map[string][]d.Receipt{"xhs": {invalid}}}, nil
	})
	f := newServices(t, panel.Services{Bridge: true, Sites: svc.NewSites(reader)})
	token := f.bridgeBearer(t, "p", uuid.NewString(), siteList, []string{"xhs", "dy"}, nil)
	raw := f.call(t, "POST", catalogPath, token, `{"operation":"list_crawl_site_statuses","arguments":{"platforms":["dy","xhs"]}}`, 200)
	var result pb.CatalogResponse
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.GetData().GetAsOf() != "2026-12-30T12:00:00.000001Z" || len(result.Data.Items) != 2 {
		t.Fatal(raw)
	}
	first, second := result.Data.Items[0], result.Data.Items[1]
	if first.Platform != "dy" || first.State != "none" || second.Platform != "xhs" || second.State != "unknown" || second.Reason != "temporarily_unavailable" || second.Current != nil || second.LastConfirmed != nil {
		t.Fatal(raw)
	}
}
