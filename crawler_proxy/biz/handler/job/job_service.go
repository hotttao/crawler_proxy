package job

import (
	"context"
	"errors"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"
	cred "media_harness/crawler_proxy/biz/domain/credential"
	d "media_harness/crawler_proxy/biz/domain/job"
	"media_harness/crawler_proxy/biz/middleware"
	"media_harness/crawler_proxy/biz/workflow/collect"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/job"
	"strings"
	"time"
)

var Workflow *collect.Workflow

func fail(c *app.RequestContext, err error) {
	status, code := 500, "storage_error"
	switch {
	case errors.Is(err, d.ErrNotFound) || errors.Is(err, cred.ErrNotFound):
		status, code = 404, "not_found"
	case errors.Is(err, cred.ErrUnavailable):
		status, code = 409, "credential_unavailable"
	case errors.Is(err, d.ErrEngineUnavailable):
		status, code = 503, "engine_unavailable"
	}
	c.JSON(status, map[string]string{"code": code, "message": code})
}
func invalid(c *app.RequestContext) {
	c.JSON(422, map[string]string{"code": "invalid_request", "message": "invalid_request"})
}
func ready(c *app.RequestContext) bool {
	if Workflow == nil {
		fail(c, d.ErrEngineUnavailable)
		return false
	}
	return true
}
func view(j d.Job) *pb.JobView {
	return &pb.JobView{Id: j.ID, Platform: j.Platform, Operation: j.Operation, Status: j.Status, CreatedAt: j.CreatedAt.Format(time.RFC3339Nano), ErrorCode: j.ErrorCode, Partial: j.Partial}
}
func SubmitJob(ctx context.Context, c *app.RequestContext) {
	if !ready(c) {
		return
	}
	var req pb.SubmitRequest
	if c.BindAndValidate(&req) != nil {
		invalid(c)
		return
	}
	if uuid.Validate(req.CredentialId) != nil || req.Params == nil {
		invalid(c)
		return
	}
	switch req.Platform {
	case "dy", "xhs", "bili", "ks", "wb", "tieba", "zhihu":
	default:
		invalid(c)
		return
	}
	p := req.Params
	if p.MaxItems == 0 {
		p.MaxItems = 20
	}
	if p.MaxItems < 1 || p.MaxItems > 100 || len(p.Urls) > 100 {
		invalid(c)
		return
	}
	if req.Operation == "search" {
		if strings.TrimSpace(p.Keywords) == "" || len(p.Keywords) > 1000 {
			invalid(c)
			return
		}
	} else if req.Operation == "detail" {
		if len(p.Urls) == 0 {
			invalid(c)
			return
		}
		for _, v := range p.Urls {
			if strings.TrimSpace(v) == "" || len(v) > 4096 {
				invalid(c)
				return
			}
		}
	} else {
		invalid(c)
		return
	}
	j, err := Workflow.Submit(ctx, d.Job{OwnerID: middleware.Owner(ctx), CredentialID: req.CredentialId, Platform: req.Platform, Operation: req.Operation, Params: d.Params{Keywords: p.Keywords, URLs: p.Urls, MaxItems: int(p.MaxItems), Comments: p.Comments}})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(202, &pb.Submission{JobId: j.ID, Status: j.Status})
}
func ListJobs(ctx context.Context, c *app.RequestContext) {
	if !ready(c) {
		return
	}
	var req pb.PageRequest
	if c.BindAndValidate(&req) != nil || req.Limit < 0 || req.Limit > 100 || req.Offset < 0 {
		invalid(c)
		return
	}
	if req.Limit == 0 {
		req.Limit = 20
	}
	items, total, err := Workflow.Repo.List(ctx, middleware.Owner(ctx), int(req.Limit), int(req.Offset))
	if err != nil {
		fail(c, err)
		return
	}
	out := &pb.JobList{Items: make([]*pb.JobView, 0, len(items)), Total: int32(total)}
	for _, j := range items {
		out.Items = append(out.Items, view(j))
	}
	c.JSON(200, out)
}
func GetJob(ctx context.Context, c *app.RequestContext) {
	if !ready(c) {
		return
	}
	var req pb.JobRequest
	if c.BindAndValidate(&req) != nil || uuid.Validate(req.Id) != nil {
		invalid(c)
		return
	}
	j, err := Workflow.Repo.Get(ctx, middleware.Owner(ctx), req.Id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, view(j))
}
func CancelJob(ctx context.Context, c *app.RequestContext) {
	if !ready(c) {
		return
	}
	var req pb.JobRequest
	if c.BindAndValidate(&req) != nil || uuid.Validate(req.Id) != nil {
		invalid(c)
		return
	}
	j, err := Workflow.Repo.Cancel(ctx, middleware.Owner(ctx), req.Id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, view(j))
}
func ListResults(ctx context.Context, c *app.RequestContext) {
	if !ready(c) {
		return
	}
	var req pb.ResultRequest
	if c.BindAndValidate(&req) != nil || uuid.Validate(req.Id) != nil || req.Limit < 0 || req.Limit > 100 || req.Offset < 0 {
		invalid(c)
		return
	}
	if req.Limit == 0 {
		req.Limit = 20
	}
	items, total, err := Workflow.Repo.Results(ctx, middleware.Owner(ctx), req.Id, int(req.Limit), int(req.Offset))
	if err != nil {
		fail(c, err)
		return
	}
	out := &pb.ResultList{Items: make([]*pb.ResultView, 0, len(items)), Total: int32(total)}
	for _, v := range items {
		out.Items = append(out.Items, &pb.ResultView{Kind: v.Kind, PayloadJson: v.Payload})
	}
	c.JSON(200, out)
}
