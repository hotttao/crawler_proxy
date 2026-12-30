package credential

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// SiteQuery is restricted to one verified source. An exact lookup additionally
// selects one receipt from the same snapshot as the current site status.
type SiteQuery struct {
	OwnerID, BrowserID     string
	Platforms              []string
	IntentID, CredentialID string
}

func ValidSitePlatforms(platforms []string) bool {
	if len(platforms) < 1 || len(platforms) > 7 {
		return false
	}
	seen := map[string]bool{}
	for _, platform := range platforms {
		if !ValidPlatform(platform) || seen[platform] {
			return false
		}
		seen[platform] = true
	}
	return true
}

type SiteReader interface {
	SiteSnapshot(context.Context, SiteQuery) (SiteSnapshot, error)
}

// Receipt contains only consent metadata. It cannot release site material.
type Receipt struct {
	Account
	IntentID, Status string
	Purposes         []string
	ConfirmedAt      *time.Time
}

type SiteSnapshot struct {
	AsOf    time.Time
	Pending map[string]Intent
	History map[string][]Receipt
	Receipt *Receipt
}

type SiteStatus struct {
	Platform, State, Reason string
	Pending                 *Intent
	Current, LastConfirmed  *Receipt
}

// Invalid metadata cannot be evidence of either consent or its absence.
func (r Receipt) ValidFor(browser, platform string, asOf time.Time) bool {
	if r.Platform != platform || uuid.Validate(r.CredentialID) != nil || uuid.Validate(r.IntentID) != nil ||
		r.ConfirmedAt != nil && (r.ConfirmedAt.IsZero() || r.ConfirmedAt.After(asOf)) {
		return false
	}
	_, err := (Request{BrowserID: browser, Platform: platform, Purposes: r.Purposes, ExpiresAt: r.ExpiresAt}).Normalize()
	return err == nil
}

func (r Receipt) At(now time.Time) Receipt {
	if r.Status == "active" && !now.Before(r.ExpiresAt) {
		r.Status = "expired"
	}
	return r
}

// History is ordered by currently usable reference first, then confirmation
// time descending with unknown times first. Two rows suffice to detect a tie
// or a legacy entry whose order relative to the others cannot be established.
func (s SiteSnapshot) Status(platform string) SiteStatus {
	site := SiteStatus{Platform: platform, State: "none"}
	if i, ok := s.Pending[platform]; ok && s.AsOf.Before(i.ConfirmBefore) {
		site.Pending = &i
	}
	history := s.History[platform]
	if len(history) == 0 {
		return site
	}
	latest := history[0].At(s.AsOf)
	if latest.Status == "active" {
		site.Current = &latest
	} else if len(history) > 1 && (latest.ConfirmedAt == nil || history[1].ConfirmedAt == nil || latest.ConfirmedAt.Equal(*history[1].ConfirmedAt)) {
		site.State, site.Reason = "unknown", "history_ambiguous"
		return site
	}
	site.State, site.LastConfirmed = latest.Status, &latest
	return site
}
