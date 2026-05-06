// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	storepkg "github.com/workergraph/workergraph/internal/store"
	memory "github.com/workergraph/workergraph/internal/store/memory"
)

func TestResolutionStateStore_UpsertAndList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	rec := storepkg.ResolutionStateRecord{
		IncidentID: "inc-1",
		Payload:    []byte(`{"phase":"verifying"}`),
		UpdatedAt:  time.Now().UTC(),
	}
	if err := store.UpsertResolutionState(ctx, rec); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	states, err := store.ListResolutionStates(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(states) != 1 || states[0].IncidentID != "inc-1" {
		t.Fatalf("unexpected states: %+v", states)
	}
	if string(states[0].Payload) != `{"phase":"verifying"}` {
		t.Fatalf("unexpected payload: %s", states[0].Payload)
	}
}

func TestResolutionStateStore_UpsertReplacesExisting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	if err := store.UpsertResolutionState(ctx, storepkg.ResolutionStateRecord{IncidentID: "inc-1", Payload: []byte(`{"phase":"detected"}`)}); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if err := store.UpsertResolutionState(ctx, storepkg.ResolutionStateRecord{IncidentID: "inc-1", Payload: []byte(`{"phase":"resolved"}`)}); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	states, err := store.ListResolutionStates(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(states) != 1 {
		t.Fatalf("expected exactly 1 state after replace, got %d", len(states))
	}
	if string(states[0].Payload) != `{"phase":"resolved"}` {
		t.Fatalf("expected replaced payload, got %s", states[0].Payload)
	}
}

func TestResolutionStateStore_Delete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	if err := store.UpsertResolutionState(ctx, storepkg.ResolutionStateRecord{IncidentID: "inc-1", Payload: []byte(`{}`)}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := store.DeleteResolutionState(ctx, "inc-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	states, err := store.ListResolutionStates(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(states) != 0 {
		t.Fatalf("expected no states after delete, got %d", len(states))
	}
}

func TestResolutionStateStore_EmptyIDRejected(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()
	err := store.UpsertResolutionState(ctx, storepkg.ResolutionStateRecord{IncidentID: "", Payload: []byte(`{}`)})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}
