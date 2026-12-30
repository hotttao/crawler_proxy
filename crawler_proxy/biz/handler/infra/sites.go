package infra

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	d "media_harness/crawler_proxy/biz/domain/credential"
	"media_harness/crawler_proxy/biz/shared/infragrant"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

const (
	listSiteStatuses = infragrant.ListSiteStatuses
	getSiteReceipt   = infragrant.GetSiteReceipt
)

func (r *request) readSites(ctx context.Context, c *app.RequestContext, a *pb.CatalogArguments) {
	id := r.claims.CorrelationID
	q := d.SiteQuery{OwnerID: r.claims.Subject, BrowserID: r.claims.BrowserID, Platforms: a.Platforms}
	if r.operation == getSiteReceipt {
		if (a.IntentId == nil) == (a.CredentialId == nil) || !validID(cmp.Or(a.GetIntentId(), a.GetCredentialId())) {
			fail(c, 422, "invalid_request", id)
			return
		}
		q.IntentID, q.CredentialID = a.GetIntentId(), a.GetCredentialId()
		q.Platforms = []string{a.GetPlatform()}
	}
	if !d.ValidSitePlatforms(q.Platforms) {
		fail(c, 422, "invalid_request", id)
		return
	}
	// Both lists are unique. Compare sets without changing the display order.
	if len(q.Platforms) != len(r.claims.Platforms) || slices.ContainsFunc(q.Platforms, func(p string) bool { return !slices.Contains(r.claims.Platforms, p) }) {
		fail(c, 403, "forbidden", id)
		return
	}
	result, err := r.Sites.Read(ctx, q)
	if err != nil {
		status, code := classify(err)
		fail(c, status, code, id)
		return
	}
	data := &pb.CatalogData{AsOf: utc(result.AsOf)}
	caps := r.capabilityData()
	if result.Receipt != nil {
		data.Receipt = receipt(result.Receipt)
		data.Site = siteItem(result.Items[0], caps)
	} else {
		for _, site := range result.Items {
			data.Items = append(data.Items, siteItem(site, caps))
		}
	}
	c.JSON(200, &pb.CatalogResponse{CorrelationId: id, Data: data})
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func receipt(r *d.Receipt) *pb.AuthorizationReceipt {
	if r == nil {
		return nil
	}
	out := &pb.AuthorizationReceipt{Platform: r.Platform, CredentialId: r.CredentialID, IntentId: r.IntentID, Label: r.Label,
		Purposes: r.Purposes, ExpiresAt: utc(r.ExpiresAt), Status: r.Status}
	if r.ConfirmedAt != nil {
		out.ConfirmedAt = utc(*r.ConfirmedAt)
	}
	return out
}

func siteItem(site d.SiteStatus, caps *pb.CatalogData) *pb.CatalogItem {
	execution := &pb.SiteExecution{Operations: []string{}}
	for _, op := range caps.Items {
		if op.Platform == site.Platform {
			execution.Operations = append(execution.Operations, op.Operation)
		}
	}
	execution.Ready = caps.GetReady() && len(execution.Operations) > 0
	item := &pb.CatalogItem{Platform: site.Platform, State: site.State, Reason: site.Reason,
		Current: receipt(site.Current), LastConfirmed: receipt(site.LastConfirmed),
		Progress: "none", Login: &pb.SiteLogin{State: "unchecked"}, Execution: execution, Actions: []string{}}
	if site.Pending != nil {
		item.Progress, item.IntentId, item.ConfirmBefore = "started", site.Pending.IntentID, utc(site.Pending.ConfirmBefore)
	}
	return item
}
