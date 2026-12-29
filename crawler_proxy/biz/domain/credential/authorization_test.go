package credential

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAuthorizationScope(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	req := Request{BrowserID: uuid.NewString(), Platform: "dy", Purposes: []string{"detail", "comments"}, ExpiresAt: now.Add(time.Minute)}
	normalized, err := req.Normalize()
	if err != nil || !slices.Equal(normalized.Purposes, []string{"comments", "detail"}) || req.Purposes[0] != "detail" {
		t.Fatal("scope canonicalization failed", err)
	}
	a := Authorization{Request: normalized, OwnerID: "u", CredentialID: uuid.NewString(), IntentID: uuid.NewString(), AccountRef: "account", Status: "active"}
	if !a.Allows("u", "dy", "detail", true, now) || a.Allows("u", "dy", "detail", false, req.ExpiresAt) ||
		a.Allows("u", "dy", "search", false, now) || a.Allows("v", "dy", "detail", false, now) ||
		a.Allows("u", "xhs", "detail", false, now) || a.Allows("u", "dy", "comments", false, now) {
		t.Fatal("incorrect owner, platform, purpose or expiry check")
	}
	for _, status := range []string{"revoked", "invalid", "unknown"} {
		a.Status = status
		if a.Allows("u", "dy", "detail", false, now) {
			t.Fatal("terminal state allowed")
		}
	}
	for _, purposes := range [][]string{nil, {"unknown"}, {"comments"}, {"detail", "detail"}, {"search", "*"}} {
		req.Purposes = purposes
		if _, err := req.Normalize(); err == nil {
			t.Fatal("invalid purposes accepted", purposes)
		}
	}
}
