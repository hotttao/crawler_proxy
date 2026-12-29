package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/golang-jwt/jwt/v5"

	panel "media_harness/crawler_proxy/biz/handler/infra"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
	"media_harness/crawler_proxy/biz/shared/infragrant"
)

type panelFixture struct {
	h   *server.Hertz
	key *ecdsa.PrivateKey
}

func newPanel(t *testing.T, jobs *jobsvc.Service) panelFixture {
	t.Helper()
	return newServices(t, panel.Services{Jobs: jobs})
}

func newServices(t *testing.T, services panel.Services) panelFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	keys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "test", "kty": "EC", "crv": "P-256", "use": "sig", "alg": "ES256",
			"x": enc(key.X.FillBytes(make([]byte, 32))), "y": enc(key.Y.FillBytes(make([]byte, 32))),
		}}})
	}))
	t.Cleanup(keys.Close)
	auth, err := infragrant.New("https://issuer.test", keys.URL)
	if err != nil {
		t.Fatal(err)
	}
	h := server.New()
	registerInfra(h, auth, services)
	return panelFixture{h, key}
}

func (f panelFixture) bearer(t *testing.T, owner, path string, ops ...string) string {
	t.Helper()
	method := "POST"
	if path == "/v1/me" {
		method = "GET"
	}
	source, actor := "panel", "control_plane"
	if path == "/mcp" {
		source, actor = "agent", "agent_gateway"
	}
	now := time.Now().Unix()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": "https://issuer.test", "aud": "service:media-crawler", "sub": owner,
		"iat": now, "exp": now + 60, "jti": rand.Text(), "purpose": "service",
		"source": source, "actor": actor, "workspace_id": "demo", "method": method,
		"path": path, "operations": ops, "policy_revision": "p1", "correlation_id": "test-call",
	})
	token.Header["kid"] = "test"
	s, err := token.SignedString(f.key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

func (f panelFixture) call(t *testing.T, method, path, bearer, body string, want int) string {
	t.Helper()
	headers := []ut.Header{{Key: "Content-Type", Value: "application/json; charset=utf-8"},
		{Key: "X-User-ID", Value: "bob"}, {Key: "X-Workspace-ID", Value: "forged"}}
	if bearer != "" {
		headers = append(headers, ut.Header{Key: "Authorization", Value: bearer})
	}
	var b *ut.Body
	if body != "" {
		b = &ut.Body{Body: strings.NewReader(body), Len: len(body)}
	}
	res := ut.PerformRequest(f.h.Engine, method, path, b, headers...).Result()
	if res.StatusCode() != want {
		t.Fatalf("%s %s: got %d want %d: %.300s", method, path, res.StatusCode(), want, res.Body())
	}
	return string(res.Body())
}

func TestInfraSurface(t *testing.T) {
	f := newPanel(t, nil)
	var routes []string
	for _, r := range f.h.Routes() {
		routes = append(routes, r.Method+" "+r.Path)
	}
	slices.Sort(routes)
	if !slices.Equal(routes, []string{"GET /health", "GET /v1/me", "POST /mcp", "POST /v1/catalog"}) {
		t.Fatalf("registered %v", routes)
	}
	legacy := server.New()
	registerLegacy(legacy)
	if res := ut.PerformRequest(legacy.Engine, "POST", "/v1/catalog", nil).Result(); res.StatusCode() != 404 {
		t.Fatal("catalog reachable in legacy mode")
	}
	if got := f.call(t, "GET", "/health", "", "", 200); got != `{"status":"ok"}` {
		t.Fatal(got)
	}
	f.call(t, "PUT", "/v1/credentials/dy", "", "", 404)
	f.call(t, "POST", "/v1/jobs", "", "", 404)
	f.call(t, "GET", "/v1/me", "", "", 401)
	me := f.bearer(t, "alice", "/v1/me", "session.read", "list_crawl_jobs", "submit_crawl_jobs")
	if got := f.call(t, "GET", "/v1/me", me, "", 200); got != `{"id":"alice","workspace_id":"demo","operations":["session.read","list_crawl_jobs"]}` {
		t.Fatal(got)
	}
	f.call(t, "GET", "/v1/me?owner=bob", me, "", 401)
	f.call(t, "GET", "/v1/me", f.bearer(t, "alice", "/v1/me", "list_crawl_jobs"), "", 403)
	f.call(t, "POST", "/v1/catalog", me, "{}", 401)
}

func TestInfraCatalog(t *testing.T) {
	f := newPanel(t, nil)
	token := f.bearer(t, "alice", "/v1/catalog", "list_crawl_capabilities", "list_crawl_jobs", "get_crawl_jobs", "submit_crawl_jobs")
	const capabilities = `{"operation":"list_crawl_capabilities","arguments":{}}`
	if got := f.call(t, "POST", "/v1/catalog", token, capabilities, 200); got != `{"data":{"items":[],"ready":false}}` {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"operation":"list_crawl_results","arguments":{}}`, 403, "forbidden"},
		{`{"operation":"submit_crawl_jobs","arguments":{}}`, 403, "forbidden"},
		{`{"operation":"list_crawl_jobs","arguments":{}}`, 503, "storage_unavailable"},
		{strings.Repeat(" ", 1<<20) + capabilities, 413, "request_too_large"},
	} {
		got := f.call(t, "POST", "/v1/catalog", token, tc.body, tc.status)
		var response struct {
			Error struct {
				Code      string
				Retryable bool
			}
			Correlation string `json:"correlation_id"`
		}
		if err := json.Unmarshal([]byte(got), &response); err != nil || response.Error.Code != tc.code || response.Error.Retryable != (tc.status == 503) || response.Correlation != "test-call" {
			t.Fatal(got)
		}
	}
	for _, bad := range []string{
		"{}", capabilities + "{}", `{"operation":"list_crawl_jobs"}`,
		`{"operation":"list_crawl_jobs","operation":"list_crawl_capabilities","arguments":{}}`,
		`{"operation":"list_crawl_jobs","arguments":{},"owner_id":"bob"}`,
		`{"operation":"list_crawl_capabilities","arguments":{"offset":0}}`,
		`{"operation":"get_crawl_jobs","arguments":{"job_ids":[]}}`,
		`{"operation":"get_crawl_jobs","arguments":{"job_ids":["bad-id"]}}`,
	} {
		f.call(t, "POST", "/v1/catalog", token, bad, 422)
	}
	for _, args := range []string{`"status":"unknown"`, `"status":""`, `"limit":0`, `"limit":21`, `"offset":-1`, `"limit":null`, `"limit":"2"`, `"limit":1,"limit":2`, `"jobIds":[]`, `"job_ids":[]`, `"owner_id":"bob"`} {
		f.call(t, "POST", "/v1/catalog", token, `{"operation":"list_crawl_jobs","arguments":{`+args+"}}", 422)
	}
}
