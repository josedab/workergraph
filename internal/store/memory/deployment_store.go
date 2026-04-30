// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertDeployment(ctx context.Context, deployment domain.Deployment) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deployment.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muDeployments.Lock()
	defer s.muDeployments.Unlock()

	s.deployments[deployment.ID] = cloneDeployment(deployment)
	return nil
}

func (s *Store) ListDeployments(ctx context.Context) ([]domain.Deployment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muDeployments.RLock()
	defer s.muDeployments.RUnlock()

	items := make([]domain.Deployment, 0, len(s.deployments))
	for _, deployment := range s.deployments {
		items = append(items, cloneDeployment(deployment))
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].DeployedAt.Equal(items[j].DeployedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].DeployedAt.After(items[j].DeployedAt)
	})
	return items, nil
}

func cloneDeployment(deployment domain.Deployment) domain.Deployment {
	return deployment
}
