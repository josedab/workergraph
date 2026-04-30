// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertMaintenanceWindow(ctx context.Context, mw domain.MaintenanceWindow) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mw.ID == "" {
		return storepkg.ErrEmptyID
	}
	now := time.Now().UTC()
	if mw.CreatedAt.IsZero() {
		mw.CreatedAt = now
	}
	mw.UpdatedAt = now
	queueIDs, err := json.Marshal(mw.QueueIDs)
	if err != nil {
		slog.Error("failed to marshal maintenance_window queue_ids", "mw_id", mw.ID, "error", err)
		queueIDs = []byte("[]")
	}
	environments, err := json.Marshal(mw.Environments)
	if err != nil {
		slog.Error("failed to marshal maintenance_window environments", "mw_id", mw.ID, "error", err)
		environments = []byte("[]")
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO maintenance_windows (id, workspace_id, title, description, start_time, end_time, queue_ids, environments, recurrence, suppress_alerts, scale_down_pct, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, title=EXCLUDED.title, description=EXCLUDED.description,
			start_time=EXCLUDED.start_time, end_time=EXCLUDED.end_time, queue_ids=EXCLUDED.queue_ids,
			environments=EXCLUDED.environments, recurrence=EXCLUDED.recurrence,
			suppress_alerts=EXCLUDED.suppress_alerts, scale_down_pct=EXCLUDED.scale_down_pct,
			created_by=EXCLUDED.created_by, updated_at=EXCLUDED.updated_at`,
		mw.ID, mw.WorkspaceID, mw.Title, mw.Description, mw.StartTime, mw.EndTime,
		queueIDs, environments, mw.Recurrence, mw.SuppressAlerts, mw.ScaleDownPct,
		mw.CreatedBy, mw.CreatedAt, mw.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) GetMaintenanceWindow(ctx context.Context, id string) (domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return domain.MaintenanceWindow{}, err
	}
	var mw domain.MaintenanceWindow
	var queueIDs, environments []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, title, description, start_time, end_time, queue_ids, environments, recurrence, suppress_alerts, scale_down_pct, created_by, created_at, updated_at FROM maintenance_windows WHERE id=$1`, id).
		Scan(&mw.ID, &mw.WorkspaceID, &mw.Title, &mw.Description, &mw.StartTime, &mw.EndTime,
			&queueIDs, &environments, &mw.Recurrence, &mw.SuppressAlerts, &mw.ScaleDownPct,
			&mw.CreatedBy, &mw.CreatedAt, &mw.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.MaintenanceWindow{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.MaintenanceWindow{}, wrapErr(err)
	}
	if err := json.Unmarshal(queueIDs, &mw.QueueIDs); err != nil {
		slog.Error("failed to unmarshal maintenance_window queue_ids", "mw_id", mw.ID, "error", err)
	}
	if err := json.Unmarshal(environments, &mw.Environments); err != nil {
		slog.Error("failed to unmarshal maintenance_window environments", "mw_id", mw.ID, "error", err)
	}
	return mw, nil
}

func (s *Store) ListMaintenanceWindows(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, title, description, start_time, end_time, queue_ids, environments, recurrence, suppress_alerts, scale_down_pct, created_by, created_at, updated_at FROM maintenance_windows ORDER BY start_time, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.MaintenanceWindow
	for rows.Next() {
		var mw domain.MaintenanceWindow
		var queueIDs, environments []byte
		if err := rows.Scan(&mw.ID, &mw.WorkspaceID, &mw.Title, &mw.Description, &mw.StartTime, &mw.EndTime,
			&queueIDs, &environments, &mw.Recurrence, &mw.SuppressAlerts, &mw.ScaleDownPct,
			&mw.CreatedBy, &mw.CreatedAt, &mw.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		if err := json.Unmarshal(queueIDs, &mw.QueueIDs); err != nil {
			slog.Error("failed to unmarshal maintenance_window queue_ids", "mw_id", mw.ID, "error", err)
		}
		if err := json.Unmarshal(environments, &mw.Environments); err != nil {
			slog.Error("failed to unmarshal maintenance_window environments", "mw_id", mw.ID, "error", err)
		}
		items = append(items, mw)
	}
	return items, rows.Err()
}

func (s *Store) DeleteMaintenanceWindow(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM maintenance_windows WHERE id=$1`, id)
	if err != nil {
		return wrapErr(err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return storepkg.ErrNotFound
	}
	return nil
}

func (s *Store) ListActiveWindows(ctx context.Context, now time.Time) ([]domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, title, description, start_time, end_time, queue_ids, environments, recurrence, suppress_alerts, scale_down_pct, created_by, created_at, updated_at FROM maintenance_windows WHERE start_time <= $1 AND end_time > $1 ORDER BY start_time, id`, now)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.MaintenanceWindow
	for rows.Next() {
		var mw domain.MaintenanceWindow
		var queueIDs, environments []byte
		if err := rows.Scan(&mw.ID, &mw.WorkspaceID, &mw.Title, &mw.Description, &mw.StartTime, &mw.EndTime,
			&queueIDs, &environments, &mw.Recurrence, &mw.SuppressAlerts, &mw.ScaleDownPct,
			&mw.CreatedBy, &mw.CreatedAt, &mw.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		if err := json.Unmarshal(queueIDs, &mw.QueueIDs); err != nil {
			slog.Error("failed to unmarshal maintenance_window queue_ids", "mw_id", mw.ID, "error", err)
		}
		if err := json.Unmarshal(environments, &mw.Environments); err != nil {
			slog.Error("failed to unmarshal maintenance_window environments", "mw_id", mw.ID, "error", err)
		}
		items = append(items, mw)
	}
	return items, rows.Err()
}
