// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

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
	if worker.LastHeartbeatAt.IsZero() {
		worker.LastHeartbeatAt = currentUTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO workers (id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, pool_id=EXCLUDED.pool_id, technology=EXCLUDED.technology,
			host=EXCLUDED.host, region=EXCLUDED.region, status=EXCLUDED.status,
			occupancy=EXCLUDED.occupancy, last_heartbeat_at=EXCLUDED.last_heartbeat_at`,
		worker.ID, worker.WorkspaceID, worker.PoolID, string(worker.Technology),
		worker.Host, worker.Region, string(worker.Status), worker.Occupancy, worker.LastHeartbeatAt)
	return wrapErr(err)
}

func (s *Store) ListWorkers(ctx context.Context, filters domain.WorkerFilters) ([]domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.PoolID != "" {
		n++
		query += fmt.Sprintf(" AND pool_id=$%d", n)
		args = append(args, filters.PoolID)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.Region != "" {
		n++
		query += fmt.Sprintf(" AND region=$%d", n)
		args = append(args, filters.Region)
	}
	if filters.Technology != "" {
		n++
		query += fmt.Sprintf(" AND technology=$%d", n)
		args = append(args, string(filters.Technology))
	}
	query += " ORDER BY id"
	if filters.Limit > 0 {
		n++
		query += fmt.Sprintf(" LIMIT $%d", n)
		args = append(args, filters.Limit)
	}
	if filters.Offset > 0 {
		n++
		query += fmt.Sprintf(" OFFSET $%d", n)
		args = append(args, filters.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Worker
	for rows.Next() {
		w, err := scanWorker(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (s *Store) ListWorkersByPoolIDs(ctx context.Context, poolIDs []string, technology domain.Technology) ([]domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(poolIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(poolIDs))
	args := make([]interface{}, len(poolIDs))
	for i, id := range poolIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	query := fmt.Sprintf(`SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE pool_id IN (%s)`, strings.Join(placeholders, ","))
	if technology != "" {
		args = append(args, string(technology))
		query += fmt.Sprintf(" AND technology=$%d", len(args))
	}
	query += " ORDER BY id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.Worker
	for rows.Next() {
		w, err := scanWorker(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (s *Store) GetWorker(ctx context.Context, id string) (domain.Worker, error) {
	if err := ctx.Err(); err != nil {
		return domain.Worker{}, err
	}
	var w domain.Worker
	var tech, status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, pool_id, technology, host, region, status, occupancy, last_heartbeat_at FROM workers WHERE id=$1`, id).
		Scan(&w.ID, &w.WorkspaceID, &w.PoolID, &tech, &w.Host, &w.Region, &status, &w.Occupancy, &w.LastHeartbeatAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Worker{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Worker{}, wrapErr(err)
	}
	w.Technology = domain.Technology(tech)
	w.Status = domain.WorkerStatus(status)
	return w, nil
}

// --- WorkerPool Store ---

func (s *Store) UpsertWorkerPool(ctx context.Context, pool domain.WorkerPool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pool.ID == "" {
		return storepkg.ErrEmptyID
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO worker_pools (id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, service=EXCLUDED.service, technology=EXCLUDED.technology,
			environment=EXCLUDED.environment, region=EXCLUDED.region, desired_capacity=EXCLUDED.desired_capacity,
			actual_capacity=EXCLUDED.actual_capacity, status=EXCLUDED.status`,
		pool.ID, pool.WorkspaceID, pool.Service, string(pool.Technology),
		pool.Environment, pool.Region, pool.DesiredCapacity, pool.ActualCapacity, string(pool.Status))
	return wrapErr(err)
}

func (s *Store) ListWorkerPools(ctx context.Context) ([]domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status FROM worker_pools ORDER BY id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.WorkerPool
	for rows.Next() {
		var p domain.WorkerPool
		var tech, status string
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Service, &tech, &p.Environment, &p.Region,
			&p.DesiredCapacity, &p.ActualCapacity, &status); err != nil {
			return nil, wrapErr(err)
		}
		p.Technology = domain.Technology(tech)
		p.Status = domain.WorkerPoolStatus(status)
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Store) GetWorkerPool(ctx context.Context, id string) (domain.WorkerPool, error) {
	if err := ctx.Err(); err != nil {
		return domain.WorkerPool{}, err
	}
	var p domain.WorkerPool
	var tech, status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, service, technology, environment, region, desired_capacity, actual_capacity, status FROM worker_pools WHERE id=$1`, id).
		Scan(&p.ID, &p.WorkspaceID, &p.Service, &tech, &p.Environment, &p.Region, &p.DesiredCapacity, &p.ActualCapacity, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.WorkerPool{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.WorkerPool{}, wrapErr(err)
	}
	p.Technology = domain.Technology(tech)
	p.Status = domain.WorkerPoolStatus(status)
	return p, nil
}
