// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertJob(ctx context.Context, job domain.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if job.ID == "" {
		return storepkg.ErrEmptyID
	}
	now := time.Now().UTC()
	if job.CreatedAt.IsZero() {
		job.CreatedAt = now
	}
	job.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs (id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, queue_id=EXCLUDED.queue_id, job_type=EXCLUDED.job_type,
			status=EXCLUDED.status, correlation_id=EXCLUDED.correlation_id,
			payload_classification=EXCLUDED.payload_classification, updated_at=EXCLUDED.updated_at`,
		job.ID, job.WorkspaceID, job.QueueID, job.JobType, string(job.Status),
		job.CorrelationID, job.PayloadClassification, job.CreatedAt, job.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) ListJobs(ctx context.Context, filters domain.JobFilters) ([]domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at FROM jobs WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.QueueID != "" {
		n++
		query += fmt.Sprintf(" AND queue_id=$%d", n)
		args = append(args, filters.QueueID)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.JobType != "" {
		n++
		query += fmt.Sprintf(" AND job_type=$%d", n)
		args = append(args, filters.JobType)
	}
	if filters.CorrelationID != "" {
		n++
		query += fmt.Sprintf(" AND correlation_id=$%d", n)
		args = append(args, filters.CorrelationID)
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
	var items []domain.Job
	for rows.Next() {
		var j domain.Job
		var status string
		if err := rows.Scan(&j.ID, &j.WorkspaceID, &j.QueueID, &j.JobType, &status,
			&j.CorrelationID, &j.PayloadClassification, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		j.Status = domain.JobStatus(status)
		items = append(items, j)
	}
	return items, rows.Err()
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return domain.Job{}, err
	}
	var j domain.Job
	var status string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, queue_id, job_type, status, correlation_id, payload_classification, created_at, updated_at FROM jobs WHERE id=$1`, id).
		Scan(&j.ID, &j.WorkspaceID, &j.QueueID, &j.JobType, &status, &j.CorrelationID, &j.PayloadClassification, &j.CreatedAt, &j.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Job{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Job{}, wrapErr(err)
	}
	j.Status = domain.JobStatus(status)
	return j, nil
}
