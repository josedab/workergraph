// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertSLO(ctx context.Context, slo domain.SLO) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if slo.ID == "" {
		return storepkg.ErrEmptyID
	}
	now := time.Now().UTC()
	if slo.CreatedAt.IsZero() {
		slo.CreatedAt = now
	}
	slo.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO slos (id, workspace_id, queue_id, name, description, metric, target, window, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, queue_id=EXCLUDED.queue_id, name=EXCLUDED.name,
			description=EXCLUDED.description, metric=EXCLUDED.metric, target=EXCLUDED.target,
			window=EXCLUDED.window, updated_at=EXCLUDED.updated_at`,
		slo.ID, slo.WorkspaceID, slo.QueueID, slo.Name, slo.Description,
		slo.Metric, slo.Target, slo.Window, slo.CreatedAt, slo.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) GetSLO(ctx context.Context, id string) (domain.SLO, error) {
	if err := ctx.Err(); err != nil {
		return domain.SLO{}, err
	}
	var slo domain.SLO
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, queue_id, name, description, metric, target, window, created_at, updated_at FROM slos WHERE id=$1`, id).
		Scan(&slo.ID, &slo.WorkspaceID, &slo.QueueID, &slo.Name, &slo.Description,
			&slo.Metric, &slo.Target, &slo.Window, &slo.CreatedAt, &slo.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SLO{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.SLO{}, wrapErr(err)
	}
	return slo, nil
}

func (s *Store) ListSLOs(ctx context.Context) ([]domain.SLO, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, queue_id, name, description, metric, target, window, created_at, updated_at FROM slos ORDER BY name, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.SLO
	for rows.Next() {
		var slo domain.SLO
		if err := rows.Scan(&slo.ID, &slo.WorkspaceID, &slo.QueueID, &slo.Name, &slo.Description,
			&slo.Metric, &slo.Target, &slo.Window, &slo.CreatedAt, &slo.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		items = append(items, slo)
	}
	return items, rows.Err()
}

func (s *Store) DeleteSLO(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM slos WHERE id=$1`, id)
	if err != nil {
		return wrapErr(err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return storepkg.ErrNotFound
	}
	return nil
}
