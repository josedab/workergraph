// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// EnvelopeStore provides time-series envelope persistence with efficient
// range queries for replay and analytics.
type EnvelopeStore interface {
	AppendEnvelope(ctx context.Context, env domain.Envelope) error
	AppendEnvelopes(ctx context.Context, envs []domain.Envelope) error
	ListEnvelopes(ctx context.Context, filter EnvelopeFilter) ([]domain.Envelope, error)
	CountEnvelopes(ctx context.Context, filter EnvelopeFilter) (int64, error)
}

// EnvelopeFilter provides filtering for envelope queries.
type EnvelopeFilter struct {
	WorkspaceID string
	EntityType  string
	EntityID    string
	EventType   string
	Since       time.Time
	Until       time.Time
	Limit       int
}

// AppendEnvelope stores a single envelope.
func (s *Store) AppendEnvelope(ctx context.Context, env domain.Envelope) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	metaJSON, err := json.Marshal(env.SourceMetadata)
	if err != nil {
		metaJSON = []byte("{}")
	}

	normalizedJSON, err := json.Marshal(env.Normalized)
	if err != nil {
		normalizedJSON = []byte("{}")
	}

	sourceJSON, err := json.Marshal(env.Source)
	if err != nil {
		sourceJSON = []byte("{}")
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO envelopes (event_id, workspace_id, source, entity_type, entity_id, event_type, occurred_at, normalized, source_metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (event_id) DO NOTHING`,
		env.EventID, env.WorkspaceID, string(sourceJSON), env.EntityType, env.EntityID,
		env.EventType, env.OccurredAt, string(normalizedJSON), string(metaJSON),
	)
	return wrapErr(err)
}

// AppendEnvelopes stores multiple envelopes in a single transaction.
func (s *Store) AppendEnvelopes(ctx context.Context, envs []domain.Envelope) error {
	if len(envs) == 0 {
		return nil
	}

	return s.InTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO envelopes (event_id, workspace_id, source, entity_type, entity_id, event_type, occurred_at, normalized, source_metadata)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (event_id) DO NOTHING`)
		if err != nil {
			return fmt.Errorf("postgres: prepare envelope insert: %w", err)
		}
		defer stmt.Close()

		for _, env := range envs {
			metaJSON, _ := json.Marshal(env.SourceMetadata)
			normalizedJSON, _ := json.Marshal(env.Normalized)
			sourceJSON, _ := json.Marshal(env.Source)

			if _, err := stmt.ExecContext(ctx,
				env.EventID, env.WorkspaceID, string(sourceJSON), env.EntityType, env.EntityID,
				env.EventType, env.OccurredAt, string(normalizedJSON), string(metaJSON),
			); err != nil {
				return wrapErr(err)
			}
		}
		return nil
	})
}

// ListEnvelopes retrieves envelopes matching the given filter.
func (s *Store) ListEnvelopes(ctx context.Context, filter EnvelopeFilter) ([]domain.Envelope, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	query := `SELECT event_id, workspace_id, source, entity_type, entity_id, event_type, occurred_at, normalized, source_metadata
		FROM envelopes WHERE 1=1`
	var args []interface{}
	argN := 1

	if filter.WorkspaceID != "" {
		query += fmt.Sprintf(` AND workspace_id=$%d`, argN)
		args = append(args, filter.WorkspaceID)
		argN++
	}
	if filter.EntityType != "" {
		query += fmt.Sprintf(` AND entity_type=$%d`, argN)
		args = append(args, filter.EntityType)
		argN++
	}
	if filter.EntityID != "" {
		query += fmt.Sprintf(` AND entity_id=$%d`, argN)
		args = append(args, filter.EntityID)
		argN++
	}
	if filter.EventType != "" {
		query += fmt.Sprintf(` AND event_type=$%d`, argN)
		args = append(args, filter.EventType)
		argN++
	}
	if !filter.Since.IsZero() {
		query += fmt.Sprintf(` AND occurred_at >= $%d`, argN)
		args = append(args, filter.Since)
		argN++
	}
	if !filter.Until.IsZero() {
		query += fmt.Sprintf(` AND occurred_at <= $%d`, argN)
		args = append(args, filter.Until)
		argN++
	}

	query += ` ORDER BY occurred_at DESC`
	limit := filter.Limit
	if limit <= 0 {
		limit = 1000
	}
	if limit > 10000 {
		limit = 10000
	}
	query += fmt.Sprintf(` LIMIT $%d`, argN)
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	var envelopes []domain.Envelope
	for rows.Next() {
		var env domain.Envelope
		var sourceJSON, normalizedJSON, metaJSON string
		if err := rows.Scan(&env.EventID, &env.WorkspaceID, &sourceJSON, &env.EntityType, &env.EntityID,
			&env.EventType, &env.OccurredAt, &normalizedJSON, &metaJSON); err != nil {
			return nil, wrapErr(err)
		}
		json.Unmarshal([]byte(sourceJSON), &env.Source)
		json.Unmarshal([]byte(normalizedJSON), &env.Normalized)
		json.Unmarshal([]byte(metaJSON), &env.SourceMetadata)
		envelopes = append(envelopes, env)
	}
	return envelopes, rows.Err()
}

// CountEnvelopes counts envelopes matching the given filter.
func (s *Store) CountEnvelopes(ctx context.Context, filter EnvelopeFilter) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	query := `SELECT COUNT(*) FROM envelopes WHERE 1=1`
	var args []interface{}
	argN := 1

	if filter.WorkspaceID != "" {
		query += fmt.Sprintf(` AND workspace_id=$%d`, argN)
		args = append(args, filter.WorkspaceID)
		argN++
	}
	if filter.EntityType != "" {
		query += fmt.Sprintf(` AND entity_type=$%d`, argN)
		args = append(args, filter.EntityType)
		argN++
	}
	if !filter.Since.IsZero() {
		query += fmt.Sprintf(` AND occurred_at >= $%d`, argN)
		args = append(args, filter.Since)
		argN++
	}
	if !filter.Until.IsZero() {
		query += fmt.Sprintf(` AND occurred_at <= $%d`, argN)
		args = append(args, filter.Until)
		argN++
	}

	var count int64
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&count)
	return count, wrapErr(err)
}
