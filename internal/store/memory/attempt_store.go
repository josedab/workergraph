package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertAttempt(ctx context.Context, attempt domain.Attempt) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if attempt.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.attempts[attempt.ID] = cloneAttempt(attempt)
	return nil
}

func (s *Store) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Attempt, 0, len(s.attempts))
	for _, attempt := range s.attempts {
		if filters.JobID != "" && attempt.JobID != filters.JobID {
			continue
		}
		job, ok := s.jobs[attempt.JobID]
		if filters.QueueID != "" && (!ok || job.QueueID != filters.QueueID) {
			continue
		}
		if filters.Status != "" && ok && job.Status != filters.Status {
			continue
		}
		items = append(items, cloneAttempt(attempt))
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Number == items[j].Number {
			return items[i].ID < items[j].ID
		}
		return items[i].Number < items[j].Number
	})
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetAttempt(ctx context.Context, id string) (domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return domain.Attempt{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	attempt, ok := s.attempts[id]
	if !ok {
		return domain.Attempt{}, storepkg.ErrNotFound
	}
	return cloneAttempt(attempt), nil
}

func cloneAttempt(attempt domain.Attempt) domain.Attempt {
	return attempt
}
