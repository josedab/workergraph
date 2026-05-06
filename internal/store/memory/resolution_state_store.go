// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"time"

	storepkg "github.com/workergraph/workergraph/internal/store"
)

// UpsertResolutionState stores (or replaces) the persisted snapshot for one
// incident's autonomous resolution loop state.
func (s *Store) UpsertResolutionState(ctx context.Context, record storepkg.ResolutionStateRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if record.IncidentID == "" {
		return storepkg.ErrEmptyID
	}

	s.muResolutionStates.Lock()
	defer s.muResolutionStates.Unlock()

	record.Payload = append([]byte(nil), record.Payload...)
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}
	s.resolutionStates[record.IncidentID] = record
	return nil
}

// ListResolutionStates returns every persisted resolution loop state.
func (s *Store) ListResolutionStates(ctx context.Context) ([]storepkg.ResolutionStateRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muResolutionStates.RLock()
	defer s.muResolutionStates.RUnlock()

	items := make([]storepkg.ResolutionStateRecord, 0, len(s.resolutionStates))
	for _, record := range s.resolutionStates {
		record.Payload = append([]byte(nil), record.Payload...)
		items = append(items, record)
	}
	return items, nil
}

// DeleteResolutionState removes a persisted resolution loop state, e.g.
// once an incident has reached a terminal phase and been cleaned up.
func (s *Store) DeleteResolutionState(ctx context.Context, incidentID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.muResolutionStates.Lock()
	defer s.muResolutionStates.Unlock()

	delete(s.resolutionStates, incidentID)
	return nil
}
