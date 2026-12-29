package infragrant

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRotationAndUnknownKey(t *testing.T) {
	old, next := newSigner(t, "old"), newSigner(t, "next")
	var calls atomic.Int32
	v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/keys" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected JWKS request")
		}
		if calls.Add(1) == 1 {
			old.publish(w)
		} else {
			next.publish(w)
		}
	})
	first, second := old.bearer(t, grant()), next.bearer(t, grant())
	verify := func(header string, want error) {
		if _, err := v.Verify(t.Context(), header, "GET", "/v1/me"); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
	verify(first, nil)
	verify(first, nil)
	if calls.Load() != 1 {
		t.Fatal("did not reuse cached key")
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { verify(second, nil) })
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal("new kid should refresh exactly once")
	}
	verify(first, errInvalid)
	verify(first, errInvalid)
	verify(second, nil)
	if calls.Load() != 3 {
		t.Fatal("did not throttle unknown kid")
	}
}

func TestUnavailableKeys(t *testing.T) {
	s := newSigner(t, "key")
	auth := s.bearer(t, grant())
	duplicates, _ := json.Marshal(map[string]any{"keys": []any{s.jwk, s.jwk}})
	for name, body := range map[string]string{
		"status":    "",
		"redirect":  "",
		"malformed": "{",
		"oversized": strings.Repeat(" ", 65537),
		"duplicate": string(duplicates),
		"invalid":   `{"keys":[{"kty":"EC","kid":"key","alg":"ES256","crv":"P-256","use":"sig","x":"AA","y":"AA"}]}`,
		"empty":     `{"keys":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				switch name {
				case "status":
					w.WriteHeader(http.StatusServiceUnavailable)
				case "redirect":
					http.Redirect(w, r, "/other", http.StatusFound)
				default:
					_, _ = w.Write([]byte(body))
				}
			})
			for range 2 {
				if c, err := v.Verify(t.Context(), auth, "GET", "/v1/me"); c != nil || !errors.Is(err, ErrUnavailable) {
					t.Fatalf("got %v, want unavailable", err)
				}
			}
			if calls.Load() != 1 {
				t.Fatal("followed redirect or did not throttle outage")
			}
		})
	}
}

func TestExpiredCacheFailsClosed(t *testing.T) {
	s := newSigner(t, "key")
	auth := s.bearer(t, grant())
	var calls atomic.Int32
	v := newTestVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			s.publish(w)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	if _, err := v.Verify(t.Context(), auth, "GET", "/v1/me"); err != nil {
		t.Fatal(err)
	}
	v.keys.expires = time.Now().Add(-time.Minute)
	if c, err := v.Verify(t.Context(), auth, "GET", "/v1/me"); c != nil || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("used stale keys on outage, got %v", err)
	}
}
