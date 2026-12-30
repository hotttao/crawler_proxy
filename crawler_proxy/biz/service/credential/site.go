package credential

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	d "media_harness/crawler_proxy/biz/domain/credential"
)

type Sites struct{ reader d.SiteReader }

func NewSites(reader d.SiteReader) *Sites { return &Sites{reader} }

type SiteResult struct {
	AsOf    time.Time
	Items   []d.SiteStatus
	Receipt *d.Receipt
}

func (s *Sites) Read(ctx context.Context, q d.SiteQuery) (SiteResult, error) {
	browser, err := uuid.Parse(q.BrowserID)
	if err != nil || len(q.BrowserID) != 36 || browser == uuid.Nil || q.OwnerID == "" || !d.ValidSitePlatforms(q.Platforms) {
		return SiteResult{}, d.ErrInvalid
	}
	ref := cmp.Or(q.IntentID, q.CredentialID)
	exact := ref != ""
	if exact && (len(q.Platforms) != 1 || q.IntentID != "" && q.CredentialID != "" || len(ref) != 36 || uuid.Validate(ref) != nil) {
		return SiteResult{}, d.ErrInvalid
	}
	snapshot, err := s.reader.SiteSnapshot(ctx, q)
	if err != nil {
		return SiteResult{}, err
	}
	result := SiteResult{AsOf: snapshot.AsOf}
	if exact {
		if snapshot.Receipt == nil {
			return SiteResult{}, d.ErrNotFound
		}
		if !snapshot.Receipt.ValidFor(q.BrowserID, q.Platforms[0], snapshot.AsOf) ||
			q.IntentID != "" && !strings.EqualFold(q.IntentID, snapshot.Receipt.IntentID) ||
			q.CredentialID != "" && !strings.EqualFold(q.CredentialID, snapshot.Receipt.CredentialID) {
			return SiteResult{}, errors.New("invalid receipt metadata")
		}
		receipt := snapshot.Receipt.At(snapshot.AsOf)
		result.Receipt = &receipt
	}
	for _, platform := range q.Platforms {
		site := snapshot.Status(platform)
		if site.LastConfirmed != nil && !site.LastConfirmed.ValidFor(q.BrowserID, platform, snapshot.AsOf) {
			site = d.SiteStatus{Platform: platform, State: "unknown", Reason: "temporarily_unavailable"}
		}
		result.Items = append(result.Items, site)
	}
	return result, nil
}
