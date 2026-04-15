package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
)

func (s *Store) UpsertDeployment(ctx context.Context, deployment domain.Deployment) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.deployments[deployment.ID] = deployment
	return nil
}

func (s *Store) ListDeployments(ctx context.Context) ([]domain.Deployment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]domain.Deployment, 0, len(s.deployments))
	for _, deployment := range s.deployments {
		items = append(items, deployment)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].DeployedAt.Equal(items[j].DeployedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].DeployedAt.After(items[j].DeployedAt)
	})
	return items, nil
}
