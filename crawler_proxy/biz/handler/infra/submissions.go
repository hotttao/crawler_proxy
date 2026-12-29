package infra

import (
	"context"

	d "media_harness/crawler_proxy/biz/domain/job"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

const (
	submitJobs    = "submit_crawl_jobs"
	cancelJobs    = "cancel_crawl_jobs"
	getSubmission = "get_crawl_submission"
)

// Translate and validate every item before allowing the first commit.
func submissions(owner string, items []*pb.Submission) ([]d.Job, error) {
	jobs := make([]d.Job, 0, len(items))
	keys := map[string]bool{}
	for _, item := range items {
		p := item.Params
		if keys[item.RequestKey] || p == nil || p.MaxItems != nil && *p.MaxItems == 0 || p.Keywords != nil && item.Operation == "detail" {
			return nil, d.ErrInvalidSubmission
		}
		keys[item.RequestKey] = true
		j, err := d.Submission(d.Job{
			OwnerID: owner, RequestKey: item.RequestKey, CredentialID: item.CredentialId, Platform: item.Platform, Operation: item.Operation,
			Params: d.Params{URLs: p.Urls, Keywords: p.GetKeywords(), MaxItems: int(p.GetMaxItems()), Comments: p.GetComments()},
		})
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

func (r *request) mutations(ctx context.Context, op string, a *pb.CatalogArguments) (*pb.CatalogData, int, error) {
	owner := r.claims.Subject
	data := &pb.CatalogData{Items: []*pb.CatalogItem{}}
	if op == getSubmission {
		if !d.ValidRequestKey(a.GetRequestKey()) {
			return nil, 0, d.ErrInvalidSubmission
		}
		job, err := r.Tasks.Receipt(ctx, owner, a.GetRequestKey())
		if err != nil {
			return nil, 0, err
		}
		data.Submission = summary(job)
		return data, 200, nil
	}
	status, n := 200, len(a.JobIds)
	var jobs []d.Job
	if op == submitJobs {
		var err error
		jobs, err = submissions(owner, a.Items)
		if err != nil {
			return nil, 0, err
		}
		status, n = 202, len(jobs)
	}
	for i := 0; i < n; i++ {
		var job d.Job
		var replay bool
		var err error
		if op == submitJobs {
			job, replay, err = r.Tasks.Submit(ctx, jobs[i])
		} else {
			job, err = r.Tasks.Cancel(ctx, owner, a.JobIds[i])
		}
		item := &pb.CatalogItem{Index: new(int32(i))}
		if err != nil {
			httpStatus, code := classify(err)
			if n == 1 {
				return nil, 0, err
			}
			status = 200
			item.Error = &pb.CatalogError{Code: code, Retryable: httpStatus == 503}
		} else {
			item.Data = &pb.CatalogItem{JobId: job.ID, Status: job.Status}
			if op == submitJobs {
				item.Data.Replayed = &replay
			}
		}
		data.Items = append(data.Items, item)
	}
	return data, status, nil
}
