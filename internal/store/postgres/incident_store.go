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

func (s *Store) UpsertIncident(ctx context.Context, incident domain.Incident) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if incident.ID == "" {
		return storepkg.ErrEmptyID
	}
	queueIDs, err := json.Marshal(incident.QueueIDs)
	if err != nil {
		slog.Error("failed to marshal incident queue_ids", "incident_id", incident.ID, "error", err)
		queueIDs = []byte("[]")
	}
	findings, err := json.Marshal(incident.Findings)
	if err != nil {
		slog.Error("failed to marshal incident findings", "incident_id", incident.ID, "error", err)
		findings = []byte("[]")
	}
	var resolvedAt *time.Time
	if !incident.ResolvedAt.IsZero() {
		resolvedAt = &incident.ResolvedAt
	}
	if incident.FirstSeenAt.IsZero() {
		incident.FirstSeenAt = time.Now().UTC()
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO incidents (id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			workspace_id=EXCLUDED.workspace_id, inc_type=EXCLUDED.inc_type, severity=EXCLUDED.severity,
			status=EXCLUDED.status, queue_ids=EXCLUDED.queue_ids, first_seen_at=EXCLUDED.first_seen_at,
			resolved_at=EXCLUDED.resolved_at, findings=EXCLUDED.findings`,
		incident.ID, incident.WorkspaceID, string(incident.IncType), string(incident.Severity),
		string(incident.Status), queueIDs, incident.FirstSeenAt, resolvedAt, findings)
	return wrapErr(err)
}

func (s *Store) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query := `SELECT id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings FROM incidents WHERE 1=1`
	args := make([]interface{}, 0)
	n := 0
	if filters.Status != "" {
		n++
		query += fmt.Sprintf(" AND status=$%d", n)
		args = append(args, string(filters.Status))
	}
	if filters.Severity != "" {
		n++
		query += fmt.Sprintf(" AND severity=$%d", n)
		args = append(args, string(filters.Severity))
	}
	if filters.QueueID != "" {
		n++
		query += fmt.Sprintf(" AND queue_ids @> $%d::jsonb", n)
		qidJSON, err := json.Marshal([]string{filters.QueueID})
		if err != nil {
			return nil, fmt.Errorf("marshal queue_id filter: %w", err)
		}
		args = append(args, string(qidJSON))
	}
	query += " ORDER BY first_seen_at DESC, id"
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
	var items []domain.Incident
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, inc)
	}
	return items, rows.Err()
}

func (s *Store) GetIncident(ctx context.Context, id string) (domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return domain.Incident{}, err
	}
	var inc domain.Incident
	var incType, severity, status string
	var queueIDs, findings []byte
	var resolvedAt *time.Time
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, inc_type, severity, status, queue_ids, first_seen_at, resolved_at, findings FROM incidents WHERE id=$1`, id).
		Scan(&inc.ID, &inc.WorkspaceID, &incType, &severity, &status, &queueIDs, &inc.FirstSeenAt, &resolvedAt, &findings)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Incident{}, storepkg.ErrNotFound
	}
	if err != nil {
		return domain.Incident{}, wrapErr(err)
	}
	inc.IncType = domain.IncidentType(incType)
	inc.Severity = domain.IncidentSeverity(severity)
	inc.Status = domain.IncidentStatus(status)
	if err := json.Unmarshal(queueIDs, &inc.QueueIDs); err != nil {
		slog.Error("failed to unmarshal incident queue_ids", "incident_id", inc.ID, "error", err)
	}
	if err := json.Unmarshal(findings, &inc.Findings); err != nil {
		slog.Error("failed to unmarshal incident findings", "incident_id", inc.ID, "error", err)
	}
	if resolvedAt != nil {
		inc.ResolvedAt = *resolvedAt
	}
	return inc, nil
}
