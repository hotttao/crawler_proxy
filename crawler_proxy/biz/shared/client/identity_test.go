package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerifiedUserAndCredentialPrecedence(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/me" {
			t.Error("unexpected auth path")
		}
		switch r.Header.Get("Authorization") {
		case "Bearer user-a":
			w.Write([]byte(`{"id":"user-a"}`))
		case "Bearer invalid":
			if r.Header.Get("Cookie") != "" {
				t.Error("invalid Bearer must not fall back to Cookie")
			}
			w.WriteHeader(401)
		default:
			if r.Header.Get("Cookie") == "token=user-b" {
				w.Write([]byte(`{"id":"user-b"}`))
			} else {
				w.WriteHeader(503)
			}
		}
	})
	client := NewIdentity("http://identity.test", "")
	client.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, r)
		return recorder.Result(), nil
	})
	if user, err := client.Authenticate(context.Background(), "Bearer user-a", ""); err != nil || user != "user-a" {
		t.Fatalf("user: %s %v", user, err)
	}
	if _, err := client.Authenticate(context.Background(), "Bearer invalid", "token=user-b"); !errors.Is(err, ErrIdentityRequired) {
		t.Fatal("invalid Bearer accepted")
	}
	if user, err := client.Authenticate(context.Background(), "", "token=user-b"); err != nil || user != "user-b" {
		t.Fatal("session user not resolved")
	}
	if _, err := client.Authenticate(context.Background(), "", ""); !errors.Is(err, ErrIdentityRequired) {
		t.Fatal("anonymous identity accepted")
	}
	client.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })
	if _, err := client.Authenticate(context.Background(), "Bearer user-a", ""); !errors.Is(err, ErrIdentityUnavailable) {
		t.Fatal("outage did not fail closed")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
