// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func TestUpsertResolutionState_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO resolution_states").
		WithArgs("inc-1", []byte(`{"phase":"verifying"}`), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertResolutionState(context.Background(), storepkg.ResolutionStateRecord{
		IncidentID: "inc-1",
		Payload:    []byte(`{"phase":"verifying"}`),
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertResolutionState_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertResolutionState(context.Background(), storepkg.ResolutionStateRecord{Payload: []byte(`{}`)})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestUpsertResolutionState_DBError(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO resolution_states").
		WillReturnError(errors.New("connection refused"))

	err := store.UpsertResolutionState(context.Background(), storepkg.ResolutionStateRecord{
		IncidentID: "inc-1",
		Payload:    []byte(`{}`),
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListResolutionStates_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"incident_id", "payload", "updated_at"}).
		AddRow("inc-1", []byte(`{"phase":"resolved"}`), currentUTC())
	mock.ExpectQuery("SELECT .+ FROM resolution_states ORDER BY").WillReturnRows(rows)

	states, err := store.ListResolutionStates(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(states) != 1 || states[0].IncidentID != "inc-1" {
		t.Fatalf("unexpected states: %+v", states)
	}
}

func TestDeleteResolutionState_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("DELETE FROM resolution_states").
		WithArgs("inc-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := store.DeleteResolutionState(context.Background(), "inc-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
