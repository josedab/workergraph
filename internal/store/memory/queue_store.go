// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertQueue(ctx context.Context, queue domain.Queue) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if queue.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muQueues.Lock()
	defer s.muQueues.Unlock()

	now := nowUTC()
	if existing, ok := s.queues[queue.ID]; ok && !existing.CreatedAt.IsZero() {
		queue.CreatedAt = existing.CreatedAt
	}
	if queue.CreatedAt.IsZero() {
		queue.CreatedAt = now
	}
	queue.UpdatedAt = now
	s.queues[queue.ID] = cloneQueue(queue)
	return nil
}

func (s *Store) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muQueues.RLock()
	defer s.muQueues.RUnlock()

	items := make([]domain.Queue, 0, len(s.queues))
	for _, queue := range s.queues {
		if filters.WorkspaceID != "" && queue.WorkspaceID != filters.WorkspaceID {
			continue
		}
		if filters.Environment != "" && queue.Environment != filters.Environment {
			continue
		}
		if filters.Status != "" && queue.Status != filters.Status {
			continue
		}
		if filters.OwnerID != "" && queue.OwnerID != filters.OwnerID {
			continue
		}
		if filters.Technology != "" && queue.Technology != filters.Technology {
			continue
		}
		if filters.RiskLevel != "" && queueRiskLevel(queue.RiskScore) != filters.RiskLevel {
			continue
		}
		items = append(items, cloneQueue(queue))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return domain.Queue{}, err
	}

	s.muQueues.RLock()
	defer s.muQueues.RUnlock()

	queue, ok := s.queues[id]
	if !ok {
		return domain.Queue{}, storepkg.ErrNotFound
	}
	return cloneQueue(queue), nil
}

func cloneQueue(queue domain.Queue) domain.Queue {
	queue.PolicyIDs = append([]string(nil), queue.PolicyIDs...)
	if queue.SourceMetadata != nil {
		metadata := make(map[string]interface{}, len(queue.SourceMetadata))
		for key, value := range queue.SourceMetadata {
			metadata[key] = value
		}
		queue.SourceMetadata = metadata
	}
	return queue
}

func queueRiskLevel(score float64) domain.RiskLevel {
	switch {
	case score >= 0.9:
		return domain.RiskLevelCritical
	case score >= 0.7:
		return domain.RiskLevelHigh
	case score >= 0.4:
		return domain.RiskLevelMedium
	default:
		return domain.RiskLevelLow
	}
}
