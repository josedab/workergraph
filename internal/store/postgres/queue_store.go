// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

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
	policyIDs, err := json.Marshal(queue.PolicyIDs)
	if err != nil {
		slog.Error("failed to marshal queue policy_ids", "queue_id", queue.ID, "error", err)
		policyIDs = []byte("[]")
	}
	sourceMeta, err := json.Marshal(queue.SourceMetadata)
	if err != nil {
		slog.Error("failed to marshal queue source_metadata", "queue_id", queue.ID, "error", err)
		sourceMeta = []byte("{}")
	}
	now := time.Now().UTC()
	if queue.CreatedAt.IsZero() {
		queue.CreatedAt = now
	}
	queue.UpdatedAt = now
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO queues (id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, name=EXCLUDED.name, technology=EXCLUDED.technology,
			environment=EXCLUDED.environment, status=EXCLUDED.status, risk_score=EXCLUDED.risk_score,
			backlog_depth=EXCLUDED.backlog_depth, retry_rate=EXCLUDED.retry_rate,
			drain_eta_seconds=EXCLUDED.drain_eta_seconds, owner_id=EXCLUDED.owner_id,
			policy_ids=EXCLUDED.policy_ids, source_metadata=EXCLUDED.source_metadata,
			updated_at=EXCLUDED.updated_at`,
		queue.ID, queue.WorkspaceID, queue.Name, string(queue.Technology), queue.Environment,
		string(queue.Status), queue.RiskScore, queue.BacklogDepth, queue.RetryRate,
		queue.DrainETASeconds, queue.OwnerID, policyIDs, sourceMeta,
		queue.CreatedAt, queue.UpdatedAt)
	return wrapErr(err)
}

func (s *Store) ListQueues(ctx context.Context, filters domain.QueueFilters) ([]domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at FROM queues WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.Environment != "" {
		n++
		query += fmt.Sprintf(" AND environment=$%d", n)
		args = append(args, filters.Environment)
	}
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.OwnerID != "" {
		n++
		query += fmt.Sprintf(" AND owner_id=$%d", n)
		args = append(args, filters.OwnerID)
	}
	if filters.Technology != "" {
		n++
		query += fmt.Sprintf(" AND technology=$%d", n)
		args = append(args, string(filters.Technology))
	}
	if filters.RiskLevel != "" {
		switch filters.RiskLevel {
		case domain.RiskLevelCritical:
			query += " AND risk_score >= 0.9"
		case domain.RiskLevelHigh:
			query += " AND risk_score >= 0.7 AND risk_score < 0.9"
		case domain.RiskLevelMedium:
			query += " AND risk_score >= 0.4 AND risk_score < 0.7"
		case domain.RiskLevelLow:
			query += " AND risk_score < 0.4"
		}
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
	var items []domain.Queue
	for rows.Next() {
		var q domain.Queue
		var tech, status string
		var policyIDs, sourceMeta []byte
		if err := rows.Scan(&q.ID, &q.WorkspaceID, &q.Name, &tech, &q.Environment, &status,
			&q.RiskScore, &q.BacklogDepth, &q.RetryRate, &q.DrainETASeconds, &q.OwnerID,
			&policyIDs, &sourceMeta, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		q.Technology = domain.Technology(tech)
		q.Status = domain.QueueStatus(status)
		if err := json.Unmarshal(policyIDs, &q.PolicyIDs); err != nil {
			slog.Error("failed to unmarshal queue policy_ids", "queue_id", q.ID, "error", err)
		}
		if err := json.Unmarshal(sourceMeta, &q.SourceMetadata); err != nil {
			slog.Error("failed to unmarshal queue source_metadata", "queue_id", q.ID, "error", err)
		}
		items = append(items, q)
	}
	return items, rows.Err()
}

func (s *Store) GetQueue(ctx context.Context, id string) (domain.Queue, error) {
	if err := ctx.Err(); err != nil {
		return domain.Queue{}, err
	}
	var q domain.Queue
	var tech, status string
	var policyIDs, sourceMeta []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, name, technology, environment, status, risk_score, backlog_depth, retry_rate, drain_eta_seconds, owner_id, policy_ids, source_metadata, created_at, updated_at FROM queues WHERE id=$1`, id).
		Scan(&q.ID, &q.WorkspaceID, &q.Name, &tech, &q.Environment, &status,
			&q.RiskScore, &q.BacklogDepth, &q.RetryRate, &q.DrainETASeconds, &q.OwnerID,
			&policyIDs, &sourceMeta, &q.CreatedAt, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Queue{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Queue{}, wrapErr(err)
	}
	q.Technology = domain.Technology(tech)
	q.Status = domain.QueueStatus(status)
	if err := json.Unmarshal(policyIDs, &q.PolicyIDs); err != nil {
		slog.Error("failed to unmarshal queue policy_ids", "queue_id", q.ID, "error", err)
	}
	if err := json.Unmarshal(sourceMeta, &q.SourceMetadata); err != nil {
		slog.Error("failed to unmarshal queue source_metadata", "queue_id", q.ID, "error", err)
	}
	return q, nil
}
