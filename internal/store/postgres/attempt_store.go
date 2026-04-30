// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertAttempt(ctx context.Context, attempt domain.Attempt) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if attempt.ID == "" {
		return storepkg.ErrEmptyID
	}
	if attempt.StartedAt.IsZero() {
		attempt.StartedAt = time.Now().UTC()
	}
	var endedAt *time.Time
	if !attempt.EndedAt.IsZero() {
		endedAt = &attempt.EndedAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO attempts (id, workspace_id, job_id, worker_id, number, status, started_at, ended_at, failure_reason, dependency)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, job_id=EXCLUDED.job_id, worker_id=EXCLUDED.worker_id,
			number=EXCLUDED.number, status=EXCLUDED.status, started_at=EXCLUDED.started_at,
			ended_at=EXCLUDED.ended_at, failure_reason=EXCLUDED.failure_reason, dependency=EXCLUDED.dependency`,
		attempt.ID, attempt.WorkspaceID, attempt.JobID, attempt.WorkerID, attempt.Number,
		string(attempt.Status), attempt.StartedAt, endedAt, attempt.FailureReason, attempt.Dependency)
	return wrapErr(err)
}

func (s *Store) ListAttempts(ctx context.Context, filters domain.JobFilters) ([]domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT a.id, a.workspace_id, a.job_id, a.worker_id, a.number, a.status, a.started_at, a.ended_at, a.failure_reason, a.dependency FROM attempts a`
	args := make([]interface{}, 0)
	n := 0
	var conditions []string
	if filters.JobID != "" {
		n++
		conditions = append(conditions, fmt.Sprintf("a.job_id=$%d", n))
		args = append(args, filters.JobID)
	}
	if filters.QueueID != "" {
		query += ` JOIN jobs j ON a.job_id = j.id`
		n++
		conditions = append(conditions, fmt.Sprintf("j.queue_id=$%d", n))
		args = append(args, filters.QueueID)
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY a.number, a.id"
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
	var items []domain.Attempt
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Store) GetAttempt(ctx context.Context, id string) (domain.Attempt, error) {
	if err := ctx.Err(); err != nil {
		return domain.Attempt{}, err
	}
	var a domain.Attempt
	var status string
	var endedAt *time.Time
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, job_id, worker_id, number, status, started_at, ended_at, failure_reason, dependency FROM attempts WHERE id=$1`, id).
		Scan(&a.ID, &a.WorkspaceID, &a.JobID, &a.WorkerID, &a.Number, &status, &a.StartedAt, &endedAt, &a.FailureReason, &a.Dependency)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Attempt{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Attempt{}, wrapErr(err)
	}
	a.Status = domain.AttemptStatus(status)
	if endedAt != nil {
		a.EndedAt = *endedAt
	}
	return a, nil
}
