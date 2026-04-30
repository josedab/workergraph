// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertWorker(ctx context.Context, worker domain.Worker) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if worker.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muPools.Lock()
	s.muWorkers.Lock()
	defer s.muWorkers.Unlock()
	defer s.muPools.Unlock()

	if worker.LastHeartbeatAt.IsZero() {
		worker.LastHeartbeatAt = nowUTC()
	}
	s.workers[worker.ID] = cloneWorker(worker)

	if worker.PoolID != "" {
		pool := s.pools[worker.PoolID]
		pool.ID = worker.PoolID
		pool.WorkspaceID = worker.WorkspaceID
		pool.Service = firstNonEmpty(pool.Service, worker.PoolID)
		pool.Technology = firstTechnology(pool.Technology, worker.Technology)
		pool.Environment = firstNonEmpty(pool.Environment, "demo")
		pool.Region = firstNonEmpty(pool.Region, worker.Region)
		pool.Status = poolStatusFromWorkers(worker.PoolID, s.workers)
		pool.ActualCapacity = workerCount(worker.PoolID, s.workers)
		if pool.DesiredCapacity == 0 {
			pool.DesiredCapacity = pool.ActualCapacity
		}
		s.pools[worker.PoolID] = pool
	}
	return nil
}

func (s *Store) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muWorkers.RLock()
	defer s.muWorkers.RUnlock()

	items := make([]domain.Worker, 0, len(s.workers))
	for _, worker := range s.workers {
		if filters.WorkspaceID != "" && worker.WorkspaceID != filters.WorkspaceID {
			continue
		}
		if filters.PoolID != "" && worker.PoolID != filters.PoolID {
			continue
		}
		if filters.Status != "" && worker.Status != filters.Status {
			continue
		}
		if filters.Region != "" && worker.Region != filters.Region {
			continue
		}
		if filters.Technology != "" && worker.Technology != filters.Technology {
			continue
		}
		items = append(items, cloneWorker(worker))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muWorkers.RLock()
	defer s.muWorkers.RUnlock()

	poolSet := make(map[string]struct{}, len(poolIDs))
	for _, id := range poolIDs {
		poolSet[id] = struct{}{}
	}

	items := make([]domain.Worker, 0)
	for _, worker := range s.workers {
		if _, ok := poolSet[worker.PoolID]; !ok {
			continue
		}
		if technology != "" && worker.Technology != technology {
			continue
		}
		items = append(items, cloneWorker(worker))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) GetWorker(ctx context.Context, id string) (domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return domain.Worker{}, err
	}

	s.muWorkers.RLock()
	defer s.muWorkers.RUnlock()

	worker, ok := s.workers[id]
	if !ok {
		return domain.Worker{}, storepkg.ErrNotFound
	}
	return cloneWorker(worker), nil
}

func cloneWorker(worker domain.Worker) domain.Worker {
	return worker
}

func (s *Store) UpsertWorkerPool(ctx context.Context, pool domain.WorkerPool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pool.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muPools.Lock()
	defer s.muPools.Unlock()

	s.pools[pool.ID] = pool
	return nil
}

func (s *Store) ListWorkerPools(ctx context.Context) ([]domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muPools.RLock()
	defer s.muPools.RUnlock()

	items := make([]domain.WorkerPool, 0, len(s.pools))
	for _, pool := range s.pools {
		items = append(items, pool)
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) GetWorkerPool(ctx context.Context, id string) (domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return domain.WorkerPool{}, err
	}

	s.muPools.RLock()
	defer s.muPools.RUnlock()

	pool, ok := s.pools[id]
	if !ok {
		return domain.WorkerPool{}, storepkg.ErrNotFound
	}
	return pool, nil
}

func poolStatusFromWorkers(poolID string, workers map[string]domain.Worker) domain.WorkerPoolStatus {
	status := domain.WorkerPoolStatusHealthy
	offline := 0
	count := 0
	for _, worker := range workers {
		if worker.PoolID != poolID {
			continue
		}
		count++
		if worker.Status == domain.WorkerStatusOffline {
			offline++
		}
	}
	if count == 0 {
		return domain.WorkerPoolStatusOffline
	}
	if offline == count {
		return domain.WorkerPoolStatusOffline
	}
	if offline > 0 {
		status = domain.WorkerPoolStatusDegraded
	}
	return status
}

func workerCount(poolID string, workers map[string]domain.Worker) int {
	count := 0
	for _, worker := range workers {
		if worker.PoolID == poolID {
			count++
		}
	}
	return count
}
