// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/store/memory"
)

// TestCleanupState_DeletesPersistedStateForTerminalIncidents is a white-box
// test (same package) so it can directly construct an IncidentState with a
// backdated UpdatedAt, which the public API has no way to do.
func TestCleanupState_DeletesPersistedStateForTerminalIncidents(t *testing.T) {
	s := memory.NewStore()
	engine := NewEngine(s, s)
	loop := NewResolutionLoop(DefaultLoopConfig(), engine, nil, nil, s, s, s)
	loop.SetStateStore(s.ResolutionStates())

	ctx := context.Background()
	state := &IncidentState{
		IncidentID: "old-inc",
		Phase:      PhaseResolved,
		UpdatedAt:  time.Now().Add(-time.Hour),
	}
	loop.mu.Lock()
	loop.active[state.IncidentID] = state
	loop.mu.Unlock()
	loop.persistState(*state)

	states, err := s.ResolutionStates().ListResolutionStates(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected 1 persisted state before cleanup, got %d", len(states))
	}

	loop.cleanupState(state)

	if _, ok := loop.ActiveIncidents()["old-inc"]; ok {
		t.Fatal("expected in-memory state to be evicted")
	}
	states, err = s.ResolutionStates().ListResolutionStates(ctx)
	if err != nil {
		t.Fatalf("list after cleanup: %v", err)
	}
	if len(states) != 0 {
		t.Fatalf("expected persisted state to be deleted after cleanup, got %d", len(states))
	}
}

// TestCleanupState_KeepsRecentTerminalIncidents ensures cleanupState only
// evicts incidents that have been idle past the retention window.
func TestCleanupState_KeepsRecentTerminalIncidents(t *testing.T) {
	s := memory.NewStore()
	engine := NewEngine(s, s)
	loop := NewResolutionLoop(DefaultLoopConfig(), engine, nil, nil, s, s, s)
	loop.SetStateStore(s.ResolutionStates())

	state := &IncidentState{
		IncidentID: "recent-inc",
		Phase:      PhaseResolved,
		UpdatedAt:  time.Now(),
	}
	loop.mu.Lock()
	loop.active[state.IncidentID] = state
	loop.mu.Unlock()

	loop.cleanupState(state)

	if _, ok := loop.ActiveIncidents()["recent-inc"]; !ok {
		t.Fatal("expected recently-updated terminal incident to remain until the retention window elapses")
	}
}
