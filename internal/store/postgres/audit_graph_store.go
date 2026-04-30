// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) AppendAuditEntry(ctx context.Context, entry domain.AuditEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if entry.ID == "" {
		return storepkg.ErrEmptyID
	}
	detail, err := json.Marshal(entry.Detail)
	if err != nil {
		slog.Error("failed to marshal audit_entry detail", "entry_id", entry.ID, "error", err)
		detail = []byte("{}")
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO audit_entries (id, workspace_id, action, actor, target_type, target_id, detail, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO NOTHING`,
		entry.ID, entry.WorkspaceID, entry.Action, entry.Actor,
		entry.TargetType, entry.TargetID, detail, entry.CreatedAt)
	return wrapErr(err)
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, action, actor, target_type, target_id, detail, created_at FROM audit_entries ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.Action, &e.Actor, &e.TargetType, &e.TargetID, &detail, &e.CreatedAt); err != nil {
			return nil, wrapErr(err)
		}
		if err := json.Unmarshal(detail, &e.Detail); err != nil {
			slog.Error("failed to unmarshal audit_entry detail", "entry_id", e.ID, "error", err)
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Store) ListAuditEntriesFiltered(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT id, workspace_id, action, actor, target_type, target_id, detail, created_at FROM audit_entries WHERE 1=1`
	args := []any{}
	argIdx := 1
	if targetType != "" {
		query += fmt.Sprintf(` AND target_type = $%d`, argIdx)
		args = append(args, targetType)
		argIdx++
	}
	if targetID != "" {
		query += fmt.Sprintf(` AND target_id = $%d`, argIdx)
		args = append(args, targetID)
		argIdx++
	}
	query += ` ORDER BY created_at DESC, id`
	if limit > 0 {
		query += fmt.Sprintf(` LIMIT $%d`, argIdx)
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	var items []domain.AuditEntry
	for rows.Next() {
		var e domain.AuditEntry
		var detail []byte
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.Action, &e.Actor, &e.TargetType, &e.TargetID, &detail, &e.CreatedAt); err != nil {
			return nil, wrapErr(err)
		}
		if err := json.Unmarshal(detail, &e.Detail); err != nil {
			slog.Error("failed to unmarshal audit_entry detail", "entry_id", e.ID, "error", err)
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Store) QueryGraph(ctx context.Context, query domain.GraphQuery) (domain.GraphResponse, error) {
	if err := ctx.Err(); err != nil {
		return domain.GraphResponse{}, err
	}
	response := domain.GraphResponse{}
	queues, _ := s.ListQueues(ctx, domain.QueueFilters{})
	for _, q := range queues {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "queue", ID: q.ID, Attributes: map[string]interface{}{"name": q.Name, "status": q.Status}})
	}
	jobs, _ := s.ListJobs(ctx, domain.JobFilters{})
	for _, j := range jobs {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "job", ID: j.ID, Attributes: map[string]interface{}{"status": j.Status, "job_type": j.JobType}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "queue_has_job", From: j.QueueID, To: j.ID})
	}
	attempts, _ := s.ListAttempts(ctx, domain.JobFilters{})
	for _, a := range attempts {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "attempt", ID: a.ID, Attributes: map[string]interface{}{"status": a.Status, "number": a.Number}})
		response.Edges = append(response.Edges, domain.GraphEdge{Type: "job_has_attempt", From: a.JobID, To: a.ID})
		if a.WorkerID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "attempt_ran_on", From: a.ID, To: a.WorkerID})
		}
	}
	workers, _ := s.ListWorkers(ctx, domain.WorkerFilters{})
	for _, w := range workers {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker", ID: w.ID, Attributes: map[string]interface{}{"status": w.Status, "pool_id": w.PoolID}})
		if w.PoolID != "" {
			response.Edges = append(response.Edges, domain.GraphEdge{Type: "pool_has_worker", From: w.PoolID, To: w.ID})
		}
	}
	pools, _ := s.ListWorkerPools(ctx)
	for _, p := range pools {
		response.Nodes = append(response.Nodes, domain.GraphNode{Type: "worker_pool", ID: p.ID, Attributes: map[string]interface{}{"status": p.Status, "service": p.Service}})
	}
	if query.Entity != "" {
		filtered := domain.GraphResponse{}
		for _, node := range response.Nodes {
			if node.Type == query.Entity {
				filtered.Nodes = append(filtered.Nodes, node)
			}
		}
		for _, edge := range response.Edges {
			if edge.Type == query.Entity {
				filtered.Edges = append(filtered.Edges, edge)
			}
		}
		if len(filtered.Nodes) > 0 || len(filtered.Edges) > 0 {
			response = filtered
		}
	}
	return response, nil
}
