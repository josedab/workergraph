// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestAppendEnvelope_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO envelopes").
		WithArgs("evt-1", "ws-1", sqlmock.AnyArg(), "queue", "q-1", "queue.depth",
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.AppendEnvelope(context.Background(), domain.Envelope{
		EventID: "evt-1", WorkspaceID: "ws-1", EntityType: "queue",
		EntityID: "q-1", EventType: "queue.depth", OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
}

func TestAppendEnvelope_CancelledContext(t *testing.T) {
	store, _ := newMockStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.AppendEnvelope(ctx, domain.Envelope{EventID: "evt-1"})
	if err == nil {
		t.Fatal("expected context error")
	}
}

func TestAppendEnvelopes_Empty(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.AppendEnvelopes(context.Background(), nil)
	if err != nil {
		t.Fatalf("expected no error for empty slice, got %v", err)
	}
}

func TestListEnvelopes_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"event_id", "workspace_id", "source", "entity_type", "entity_id",
		"event_type", "occurred_at", "normalized", "source_metadata"}).
		AddRow("evt-1", "ws-1", `{}`, "queue", "q-1", "queue.depth", now, `{}`, `{}`)
	mock.ExpectQuery("SELECT .+ FROM envelopes WHERE").
		WithArgs("ws-1", 1000).
		WillReturnRows(rows)

	envs, err := store.ListEnvelopes(context.Background(), EnvelopeFilter{WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(envs) != 1 {
		t.Fatalf("expected 1, got %d", len(envs))
	}
}

func TestCountEnvelopes_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"count"}).AddRow(42)
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("ws-1").
		WillReturnRows(rows)

	count, err := store.CountEnvelopes(context.Background(), EnvelopeFilter{WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 42 {
		t.Fatalf("expected 42, got %d", count)
	}
}

func TestCountEnvelopes_DBError(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT COUNT").
		WillReturnError(errors.New("connection lost"))

	_, err := store.CountEnvelopes(context.Background(), EnvelopeFilter{})
	if err == nil {
		t.Fatal("expected error")
	}
}
