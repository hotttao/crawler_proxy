package credential

import (
	"testing"
	"time"
)

func TestSiteReferenceTimeBoundary(t *testing.T) {
	now := time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC)
	older := now.Add(-time.Hour)
	for _, status := range []string{"active", "invalid", "revoked"} {
		r := Receipt{Account: Account{Platform: "dy", ExpiresAt: now}, Status: status, ConfirmedAt: &older}
		before := SiteSnapshot{AsOf: now.Add(-time.Microsecond), History: map[string][]Receipt{"dy": {r}}, Pending: map[string]Intent{"dy": {IntentID: "pending", ConfirmBefore: now}}}
		if s := before.Status("dy"); s.State != status || s.Pending == nil || (s.Current != nil) != (status == "active") {
			t.Fatal(s)
		}
		before.AsOf = now
		expected := status
		if status == "active" {
			expected = "expired"
		}
		if s := before.Status("dy"); s.State != expected || s.Pending != nil || s.Current != nil || s.LastConfirmed.Status != expected {
			t.Fatal(s)
		}
	}
}

func TestSiteLatestKnownReceipt(t *testing.T) {
	now := time.Now()
	older := now.Add(-time.Hour)
	latest := Receipt{Account: Account{CredentialID: "latest"}, Status: "revoked", ConfirmedAt: &now}
	previous := Receipt{Account: Account{CredentialID: "previous"}, Status: "invalid", ConfirmedAt: &older}
	s := SiteSnapshot{AsOf: now, History: map[string][]Receipt{"dy": {latest, previous}}}
	if got := s.Status("dy"); got.LastConfirmed == nil || got.LastConfirmed.CredentialID != "latest" || got.State != "revoked" {
		t.Fatal(got)
	}
}
