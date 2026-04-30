// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertRemediationPlan(ctx context.Context, plan domain.RemediationPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if plan.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muRemediations.Lock()
	defer s.muRemediations.Unlock()

	s.remediations[plan.ID] = cloneRemediationPlan(plan)
	return nil
}

func (s *Store) GetRemediationPlan(ctx context.Context, id string) (domain.RemediationPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.RemediationPlan{}, err
	}

	s.muRemediations.RLock()
	defer s.muRemediations.RUnlock()

	plan, ok := s.remediations[id]
	if !ok {
		return domain.RemediationPlan{}, storepkg.ErrNotFound
	}
	return cloneRemediationPlan(plan), nil
}

func (s *Store) ListRemediationPlans(ctx context.Context) ([]domain.RemediationPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muRemediations.RLock()
	defer s.muRemediations.RUnlock()

	items := make([]domain.RemediationPlan, 0, len(s.remediations))
	for _, plan := range s.remediations {
		items = append(items, cloneRemediationPlan(plan))
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func cloneRemediationPlan(plan domain.RemediationPlan) domain.RemediationPlan {
	plan.RequiredApprovals = append([]string(nil), plan.RequiredApprovals...)
	if plan.Steps != nil {
		steps := make([]domain.RemediationStep, len(plan.Steps))
		for i, step := range plan.Steps {
			if step.Parameters != nil {
				params := make(map[string]interface{}, len(step.Parameters))
				for k, v := range step.Parameters {
					params[k] = v
				}
				step.Parameters = params
			}
			steps[i] = step
		}
		plan.Steps = steps
	}
	plan.Rollback = append([]string(nil), plan.Rollback...)
	plan.Evidence = append([]string(nil), plan.Evidence...)
	return plan
}
