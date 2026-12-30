package infragrant

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "https://infra.test"

type testSigner struct {
	key *ecdsa.PrivateKey
	jwk map[string]string
}

func newSigner(t *testing.T, kid string) testSigner {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	return testSigner{key, map[string]string{
		"kid": kid, "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
		"x": enc(key.X.FillBytes(make([]byte, 32))), "y": enc(key.Y.FillBytes(make([]byte, 32))),
	}}
}

func (s testSigner) publish(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{s.jwk}})
}

func (s testSigner) bearer(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = s.jwk["kid"]
	raw, err := token.SignedString(s.key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + raw
}

func newTestVerifier(t *testing.T, handler http.HandlerFunc) *Verifier {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	v, err := New(issuer, server.URL+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Match identity's SignService wire format, including the scalar audience.
func grant() jwt.MapClaims {
	now := time.Now().Unix()
	return jwt.MapClaims{
		"iss": issuer, "purpose": "service", "aud": "service:media-crawler", "sub": "Owner.A",
		"source": "panel", "actor": "control_plane", "workspace_id": "w",
		"method": "GET", "path": "/v1/me", "operations": []string{"session.read", "list_crawl_jobs"},
		"iat": now, "exp": now + 60, "jti": "id", "policy_revision": "v2-r17", "correlation_id": "c1",
	}
}

func TestServiceRoutes(t *testing.T) {
	s := newSigner(t, "k")
	v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) { s.publish(w) })
	for _, tt := range []struct {
		source, actor, session, method, path string
		want                                 error
	}{
		{"panel", "control_plane", "", "GET", "/v1/me", nil},
		{"panel", "control_plane", "", "POST", "/v1/catalog", nil},
		{"agent", "agent_gateway", "", "POST", "/mcp", nil},
		{"agent", "agent_gateway", "session", "POST", "/mcp", nil},
		{"agent", "control_plane", "", "POST", "/mcp", errInvalid},
		{"panel", "agent_gateway", "", "GET", "/v1/me", errInvalid},
		{"panel", "control_plane", "session", "GET", "/v1/me", errInvalid},
		{"agent", "agent_gateway", "", "POST", "/v1/catalog", ErrForbidden},
		{"panel", "control_plane", "", "POST", "/mcp", ErrForbidden},
		{"panel", "control_plane", "", "GET", "/v1/catalog", ErrForbidden},
		{"panel", "control_plane", "", "POST", "/v1/me", ErrForbidden},
		{"panel", "control_plane", "", "POST", "/v1/credentials", ErrForbidden},
		{"app", "control_plane", "", "POST", "/v1/catalog", ErrForbidden},
		{"machine", "agent_gateway", "", "POST", "/mcp", ErrForbidden},
	} {
		g := grant()
		g["method"], g["path"], g["source"], g["actor"] = tt.method, tt.path, tt.source, tt.actor
		if tt.session != "" {
			g["session_id"] = tt.session
		}
		if tt.source == "app" {
			delete(g, "workspace_id")
			g["client_id"] = "app1"
		}
		if tt.method == "POST" {
			g["operations"] = []string{"list_crawl_capabilities"}
		}
		got, err := v.Verify(t.Context(), s.bearer(t, g), tt.method, tt.path)
		if !errors.Is(err, tt.want) || (got == nil) != (tt.want != nil) {
			t.Errorf("%+v: got %v", tt, err)
		}
		if got != nil && (got.Subject != "Owner.A" || got.WorkspaceID != "w" || got.Source != tt.source ||
			got.CorrelationID != "c1" || got.PolicyRevision != "v2-r17" || !slices.Equal(got.Operations, g["operations"].([]string))) {
			t.Errorf("%+v: lost verified grant fields", tt)
		}
	}
}

func TestManagedAgentSession(t *testing.T) {
	s := newSigner(t, "k")
	v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) { s.publish(w) })
	g := grant()
	g["source"], g["actor"], g["method"], g["path"] = "agent", "agent_gateway", "POST", "/mcp"
	g["managed_agent"], g["session_id"] = "editor", "turn"
	g["operations"] = []string{"list_crawl_capabilities"}
	got, err := v.Verify(t.Context(), s.bearer(t, g), "POST", "/mcp")
	if err != nil || got.ManagedAgent != "editor" || got.SessionID != "turn" {
		t.Fatalf("managed agent session: %v", err)
	}
	for field, value := range map[string]string{"session_id": "", "managed_agent": " ", "browser_id": "browser"} {
		invalid := maps.Clone(g)
		invalid[field] = value
		if _, err := v.Verify(t.Context(), s.bearer(t, invalid), "POST", "/mcp"); !errors.Is(err, errInvalid) {
			t.Errorf("invalid %s: %v", field, err)
		}
	}
}

func TestInvalidCredentials(t *testing.T) {
	s := newSigner(t, "k")
	v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) { s.publish(w) })
	reject := func(name, auth, method, path string) {
		t.Helper()
		if got, err := v.Verify(t.Context(), auth, method, path); got != nil || !errors.Is(err, errInvalid) {
			t.Errorf("%s: expected invalid credential, got %v", name, err)
		}
	}
	auth := s.bearer(t, grant())
	for _, value := range []string{"", "Bearer", strings.TrimPrefix(auth, "Bearer "), "Basic " + auth, "Bearer  " + auth[7:], auth + "\n", auth + ", " + auth, "Bearer " + strings.Repeat("x", 16385)} {
		reject("authorization", value, "GET", "/v1/me")
	}
	reject("different method", auth, "POST", "/v1/me")
	reject("different path", auth, "GET", "/v1/me/")
	reject("forged signature", newSigner(t, "k").bearer(t, grant()), "GET", "/v1/me")
	reject("missing kid", newSigner(t, "").bearer(t, grant()), "GET", "/v1/me")
	other := jwt.NewWithClaims(jwt.SigningMethodHS256, grant())
	other.Header["kid"] = "k"
	raw, err := other.SignedString([]byte("synthetic"))
	if err != nil {
		t.Fatal(err)
	}
	reject("wrong algorithm", "Bearer "+raw, "GET", "/v1/me")
	now := time.Now().Unix()
	for name, overrides := range map[string]jwt.MapClaims{
		"wrong issuer":         {"iss": "https://other.test"},
		"wrong purpose":        {"purpose": "app"},
		"wrong audience":       {"aud": "service:media-workflow"},
		"multiple audiences":   {"aud": []string{audience, "other"}},
		"expired":              {"iat": now - 62, "exp": now - 2},
		"future":               {"iat": now + 10, "exp": now + 30},
		"excess lifetime":      {"iat": now, "exp": now + 61},
		"missing issued":       {"iat": nil},
		"missing expiry":       {"exp": nil},
		"missing subject":      {"sub": ""},
		"blank subject":        {"sub": " "},
		"missing workspace":    {"workspace_id": ""},
		"client":               {"client_id": "client"},
		"panel with agent":     {"managed_agent": "editor"},
		"panel with browser":   {"browser_id": "browser"},
		"panel with binding":   {"binding_version": 1},
		"panel with digest":    {"body_sha256": strings.Repeat("a", 64)},
		"missing revision":     {"policy_revision": nil},
		"numeric revision":     {"policy_revision": 17},
		"missing correlation":  {"correlation_id": nil},
		"missing jti":          {"jti": nil},
		"empty operations":     {"operations": []string{}},
		"wildcard":             {"operations": []string{"*"}},
		"duplicate operations": {"operations": []string{"session.read", "session.read"}},
	} {
		g := grant()
		for key, value := range overrides {
			g[key] = value
		}
		reject(name, s.bearer(t, g), "GET", "/v1/me")
	}
}
