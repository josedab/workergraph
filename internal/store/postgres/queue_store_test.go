// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func newMockStore(t *testing.T) (*Store, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return &Store{db: db}, mock
}

func TestUpsertQueue_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO queues").
		WithArgs("q-1", "ws-1", "payments", "sidekiq", "production", "healthy",
			42.5, 0, 0.0, 0, "", sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertQueue(context.Background(), domain.Queue{
		ID: "q-1", WorkspaceID: "ws-1", Name: "payments",
		Technology: domain.TechnologySidekiq, Environment: "production",
		Status: domain.QueueStatusHealthy, RiskScore: 42.5,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestUpsertQueue_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertQueue(context.Background(), domain.Queue{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestUpsertQueue_CancelledContext(t *testing.T) {
	store, _ := newMockStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.UpsertQueue(ctx, domain.Queue{ID: "q-1"})
	if err == nil {
		t.Fatal("expected context error")
	}
}

func TestUpsertQueue_DBError(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO queues").
		WillReturnError(errors.New("connection refused"))

	err := store.UpsertQueue(context.Background(), domain.Queue{
		ID: "q-1", WorkspaceID: "ws-1", Name: "test",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGetQueue_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "technology", "environment", "status",
		"risk_score", "backlog_depth", "retry_rate", "drain_eta_seconds", "owner_id",
		"policy_ids", "source_metadata", "created_at", "updated_at"}).
		AddRow("q-1", "ws-1", "payments", "sidekiq", "production", "healthy",
			42.5, 10, 0.05, 30, "owner-1", []byte(`["p-1"]`), []byte(`{"k":"v"}`),
			currentUTC(), currentUTC())
	mock.ExpectQuery("SELECT .+ FROM queues WHERE").WithArgs("q-1").WillReturnRows(rows)

	q, err := store.GetQueue(context.Background(), "q-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if q.Name != "payments" || q.Technology != domain.TechnologySidekiq {
		t.Fatalf("unexpected queue: %+v", q)
	}
	if len(q.PolicyIDs) != 1 || q.PolicyIDs[0] != "p-1" {
		t.Fatalf("unexpected policy_ids: %v", q.PolicyIDs)
	}
}

func TestGetQueue_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM queues WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetQueue(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListQueues_NoFilters(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "technology", "environment", "status",
		"risk_score", "backlog_depth", "retry_rate", "drain_eta_seconds", "owner_id",
		"policy_ids", "source_metadata", "created_at", "updated_at"}).
		AddRow("q-1", "ws-1", "a", "sidekiq", "prod", "healthy", 0.5, 0, 0.0, 0, "", []byte("[]"), []byte("{}"), currentUTC(), currentUTC()).
		AddRow("q-2", "ws-1", "b", "celery", "staging", "degraded", 0.8, 5, 0.1, 60, "", []byte("[]"), []byte("{}"), currentUTC(), currentUTC())
	mock.ExpectQuery("SELECT .+ FROM queues WHERE").WillReturnRows(rows)

	queues, err := store.ListQueues(context.Background(), domain.QueueFilters{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(queues) != 2 {
		t.Fatalf("expected 2 queues, got %d", len(queues))
	}
}

func TestListQueues_WithFilters(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "name", "technology", "environment", "status",
		"risk_score", "backlog_depth", "retry_rate", "drain_eta_seconds", "owner_id",
		"policy_ids", "source_metadata", "created_at", "updated_at"}).
		AddRow("q-1", "ws-1", "a", "sidekiq", "prod", "healthy", 0.5, 0, 0.0, 0, "", []byte("[]"), []byte("{}"), currentUTC(), currentUTC())
	mock.ExpectQuery("SELECT .+ FROM queues WHERE").
		WithArgs("prod", "healthy", sqlmock.AnyArg()).
		WillReturnRows(rows)

	queues, err := store.ListQueues(context.Background(), domain.QueueFilters{
		Environment: "prod", Status: domain.QueueStatusHealthy, Limit: 10,
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(queues) != 1 {
		t.Fatalf("expected 1 queue, got %d", len(queues))
	}
}

func TestListQueues_CancelledContext(t *testing.T) {
	store, _ := newMockStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := store.ListQueues(ctx, domain.QueueFilters{})
	if err == nil {
		t.Fatal("expected context error")
	}
}
