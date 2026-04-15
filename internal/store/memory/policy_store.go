package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
)

func (s *Store) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.policies[policy.ID] = policy
	return nil
}

func (s *Store) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Policy, 0, len(s.policies))
	for _, policy := range s.policies {
		items = append(items, policy)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}
