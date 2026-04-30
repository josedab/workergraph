// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertPolicy(ctx context.Context, policy domain.Policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if policy.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muPolicies.Lock()
	defer s.muPolicies.Unlock()

	s.policies[policy.ID] = clonePolicy(policy)
	return nil
}

func (s *Store) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muPolicies.RLock()
	defer s.muPolicies.RUnlock()

	items := make([]domain.Policy, 0, len(s.policies))
	for _, policy := range s.policies {
		items = append(items, clonePolicy(policy))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func clonePolicy(policy domain.Policy) domain.Policy {
	if policy.Conditions != nil {
		conditions := make(map[string]interface{}, len(policy.Conditions))
		for k, v := range policy.Conditions {
			conditions[k] = v
		}
		policy.Conditions = conditions
	}
	return policy
}
