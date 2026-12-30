package infra

import (
	"context"
	"errors"
	"time"

	d "media_harness/crawler_proxy/biz/domain/credential"
	job "media_harness/crawler_proxy/biz/domain/job"
	credsvc "media_harness/crawler_proxy/biz/service/credential"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
	"media_harness/crawler_proxy/biz/workflow/authorize"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

const (
	listAccounts         = "list_crawl_accounts"
	listAuthorizations   = "list_crawl_authorizations"
	getAuthorization     = "get_crawl_authorization"
	beginAuthorization   = "begin_crawl_authorization"
	confirmAuthorization = "confirm_crawl_authorization"
	revokeAuthorization  = "revoke_crawl_authorization"
)

// Separate the operations allowed by this deployment from the scope of a
// particular signed grant. Only their intersection can ever be advertised.
type Services struct {
	Jobs       *jobsvc.Service
	Sites      *credsvc.Sites
	Bridge     bool
	Accounts   *authorize.Workflow
	Tasks      Tasks
	Manage     bool
	Enrollment bool
	Execution  bool
}

type Tasks interface {
	Submit(context.Context, job.Job) (job.Job, bool, error)
	Receipt(context.Context, string, string) (job.Job, error)
	Cancel(context.Context, string, string) (job.Job, error)
	Ready() bool
}

func (s *request) supports(op string) bool {
	if s.claims.Source == "bridge" {
		return s.Bridge && s.Sites != nil && (op == listSiteStatuses || op == getSiteReceipt)
	}
	switch op {
	case capabilities, listJobs, getJobs, listResults:
		return true
	case listAccounts, listAuthorizations, getAuthorization:
		return s.Accounts != nil
	case revokeAuthorization:
		return s.Accounts != nil && s.Manage
	case beginAuthorization, confirmAuthorization:
		return s.Accounts != nil && s.Enrollment
	case getSubmission:
		return s.Tasks != nil
	case cancelJobs:
		return s.Tasks != nil && s.Manage
	case submitJobs:
		return s.Tasks != nil && s.Execution
	default:
		return false
	}
}

func account(a d.Account) *pb.CatalogItem {
	return &pb.CatalogItem{CredentialId: a.CredentialID, Platform: a.Platform, Label: a.Label, ExpiresAt: a.ExpiresAt.UTC().Format(time.RFC3339)}
}

func authorization(a d.Summary) *pb.CatalogItem {
	item := account(a.Account)
	item.IntentId, item.BrowserId, item.Status = a.IntentID, a.BrowserID, a.Status
	item.Purposes, item.Stopping = a.Purposes, &a.Stopping
	return item
}

func (r *request) authorization(ctx context.Context, op string, a *pb.CatalogArguments) (*pb.CatalogData, error) {
	owner := r.claims.Subject
	data := &pb.CatalogData{Items: []*pb.CatalogItem{}}
	switch op {
	case listAuthorizations:
		limit := a.GetLimit()
		if limit == 0 {
			limit = maxItems
		}
		rows, total, err := r.Accounts.List(ctx, owner, int(limit), int(a.GetOffset()))
		if err != nil {
			return nil, err
		}
		data.Total = new(int32(total))
		for _, row := range rows {
			data.Items = append(data.Items, authorization(row))
		}
	case listAccounts:
		rows, err := r.Accounts.Accounts(ctx, owner, a.GetPlatform(), a.GetOperation(), a.GetComments())
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			data.Items = append(data.Items, account(row))
		}
	case beginAuthorization:
		exp, err := time.Parse(time.RFC3339, a.GetExpiresAt())
		if err != nil || exp.Nanosecond() != 0 || !validID(a.GetBrowserId()) {
			return nil, d.ErrInvalid
		}
		in, err := r.Accounts.Begin(ctx, owner, d.Request{BrowserID: a.GetBrowserId(), Platform: a.GetPlatform(), Purposes: a.Purposes, ExpiresAt: exp})
		if err != nil {
			return nil, err
		}
		data.IntentId = &in.IntentID
		data.ConfirmBefore = new(in.ConfirmBefore.UTC().Format(time.RFC3339))
	case confirmAuthorization, getAuthorization, revokeAuthorization:
		var result d.Summary
		var err error
		if op == revokeAuthorization {
			if !validID(a.GetCredentialId()) {
				return nil, d.ErrInvalid
			}
			result, err = r.Accounts.Revoke(ctx, owner, a.GetCredentialId())
		} else if !validID(a.GetIntentId()) {
			return nil, d.ErrInvalid
		} else if op == confirmAuthorization {
			if len(a.GetProofRef()) > 1024 {
				return nil, d.ErrInvalid
			}
			result, err = r.Accounts.Confirm(ctx, owner, a.GetIntentId(), a.GetProofRef())
		} else {
			result, err = r.Accounts.Receipt(ctx, owner, a.GetIntentId())
		}
		if err != nil {
			return nil, err
		}
		data.Authorization = authorization(result)
	default:
		return nil, d.ErrInvalid
	}
	return data, nil
}

func classify(err error) (int, string) {
	switch {
	case errors.Is(err, job.ErrNotFound), errors.Is(err, d.ErrNotFound):
		return 404, "not_found"
	case errors.Is(err, d.ErrInvalid), errors.Is(err, job.ErrInvalidSubmission):
		return 422, "invalid_request"
	case errors.Is(err, d.ErrUnavailable):
		return 409, "credential_unavailable"
	case errors.Is(err, job.ErrConflict):
		return 409, "request_conflict"
	case errors.Is(err, d.ErrVerifierUnavailable):
		return 503, "verifier_unavailable"
	case errors.Is(err, job.ErrEngineUnavailable):
		return 503, "engine_unavailable"
	default:
		return 503, "storage_unavailable"
	}
}
