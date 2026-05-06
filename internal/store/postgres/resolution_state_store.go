// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"time"

	storepkg "github.com/workergraph/workergraph/internal/store"
)

// UpsertResolutionState stores (or replaces) the persisted snapshot for one
// incident's autonomous resolution loop state. Payload is an opaque,
// caller-owned JSON encoding (see internal/remediation.IncidentState).
func (s *Store) UpsertResolutionState(ctx context.Context, record storepkg.ResolutionStateRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if record.IncidentID == "" {
		return storepkg.ErrEmptyID
	}
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}
	payload := record.Payload
	if payload == nil {
		payload = []byte("{}")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO resolution_states (incident_id, payload, updated_at)
		VALUES ($1,$2,$3)
		ON CONFLICT (incident_id) DO UPDATE SET
			payload=EXCLUDED.payload, updated_at=EXCLUDED.updated_at`,
		record.IncidentID, payload, record.UpdatedAt)
	return wrapErr(err)
}

// ListResolutionStates returns every persisted resolution loop state.
func (s *Store) ListResolutionStates(ctx context.Context) ([]storepkg.ResolutionStateRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT incident_id, payload, updated_at FROM resolution_states ORDER BY incident_id`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	var items []storepkg.ResolutionStateRecord
	for rows.Next() {
		var record storepkg.ResolutionStateRecord
		if err := rows.Scan(&record.IncidentID, &record.Payload, &record.UpdatedAt); err != nil {
			return nil, wrapErr(err)
		}
		items = append(items, record)
	}
	return items, rows.Err()
}

// DeleteResolutionState removes a persisted resolution loop state, e.g.
// once an incident has reached a terminal phase and been cleaned up.
func (s *Store) DeleteResolutionState(ctx context.Context, incidentID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM resolution_states WHERE incident_id = $1`, incidentID)
	return wrapErr(err)
}
