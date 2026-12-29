// Package job provides read-only queries for the Infra panel.
package job

import (
	"context"
	"strings"

	d "media_harness/crawler_proxy/biz/domain/job"
)

// Reader scopes all reads, including counts, to the verified owner. ResultsWithJob
// must check ownership before reading results and return the job from the same snapshot.
type Reader interface {
	ListByStatus(ctx context.Context, owner, status string, limit, offset int) ([]d.Job, int, error)
	Get(ctx context.Context, owner, id string) (d.Job, error)
	ResultsWithJob(ctx context.Context, owner, id string, limit, offset int) (d.Job, []d.Result, int, error)
}

type Service struct{ repo Reader }

func New(repo Reader) *Service { return &Service{repo: repo} }

func (s *Service) List(ctx context.Context, owner, status string, limit, offset int) ([]d.Job, int, error) {
	if strings.TrimSpace(owner) == "" {
		return nil, 0, d.ErrNotFound
	}
	if status != "" && !d.ValidStatus(status) {
		return nil, 0, d.ErrInvalidStatus
	}
	return s.repo.ListByStatus(ctx, owner, status, limit, offset)
}

func (s *Service) Get(ctx context.Context, owner, id string) (d.Job, error) {
	if strings.TrimSpace(owner) == "" {
		return d.Job{}, d.ErrNotFound
	}
	return s.repo.Get(ctx, owner, id)
}

func (s *Service) Results(ctx context.Context, owner, id string, limit, offset int) (d.Job, []Item, int, error) {
	if strings.TrimSpace(owner) == "" {
		return d.Job{}, nil, 0, d.ErrNotFound
	}
	j, rows, total, err := s.repo.ResultsWithJob(ctx, owner, id, limit, offset)
	if err != nil {
		return d.Job{}, nil, 0, err
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, project(j.Platform, row))
	}
	return j, items, total, nil
}
