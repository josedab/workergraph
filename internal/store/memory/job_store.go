// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertJob(ctx context.Context, job domain.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if job.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muJobs.Lock()
	defer s.muJobs.Unlock()

	now := nowUTC()
	if existing, ok := s.jobs[job.ID]; ok && !existing.CreatedAt.IsZero() {
		job.CreatedAt = existing.CreatedAt
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	s.jobs[job.ID] = cloneJob(job)
	return nil
}

func (s *Store) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muJobs.RLock()
	defer s.muJobs.RUnlock()

	items := make([]domain.Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		if filters.WorkspaceID != "" && job.WorkspaceID != filters.WorkspaceID {
			continue
		}
		if filters.QueueID != "" && job.QueueID != filters.QueueID {
			continue
		}
		if filters.Status != "" && job.Status != filters.Status {
			continue
		}
		if filters.JobType != "" && job.JobType != filters.JobType {
			continue
		}
		if filters.CorrelationID != "" && job.CorrelationID != filters.CorrelationID {
			continue
		}
		items = append(items, cloneJob(job))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return domain.Job{}, err
	}

	s.muJobs.RLock()
	defer s.muJobs.RUnlock()

	job, ok := s.jobs[id]
	if !ok {
		return domain.Job{}, storepkg.ErrNotFound
	}
	return cloneJob(job), nil
}

func cloneJob(job domain.Job) domain.Job {
	return job
}
