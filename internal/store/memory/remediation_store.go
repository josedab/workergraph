package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
)

func (s *Store) UpsertRemediationPlan(ctx context.Context, plan domain.RemediationPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.remediations[plan.ID] = plan
	return nil
}

func (s *Store) ListRemediationPlans(ctx context.Context) ([]domain.RemediationPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.RemediationPlan, 0, len(s.remediations))
	for _, plan := range s.remediations {
		items = append(items, plan)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}
