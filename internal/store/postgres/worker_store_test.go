// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func TestUpsertWorker_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO workers").
		WithArgs("w-1", "ws-1", "pool-1", "sidekiq", "host-1", "us-east-1", "busy", 0.75, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertWorker(context.Background(), domain.Worker{
		ID: "w-1", WorkspaceID: "ws-1", PoolID: "pool-1",
		Technology: domain.TechnologySidekiq, Host: "host-1", Region: "us-east-1",
		Status: domain.WorkerStatusBusy, Occupancy: 0.75,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertWorker_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertWorker(context.Background(), domain.Worker{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetWorker_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "pool_id", "technology", "host", "region", "status", "occupancy", "last_heartbeat_at"}).
		AddRow("w-1", "ws-1", "pool-1", "sidekiq", "host-1", "us-east-1", "busy", 0.75, now)
	mock.ExpectQuery("SELECT .+ FROM workers WHERE").WithArgs("w-1").WillReturnRows(rows)

	w, err := store.GetWorker(context.Background(), "w-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if w.Host != "host-1" || w.Status != domain.WorkerStatusBusy {
		t.Fatalf("unexpected worker: %+v", w)
	}
}

func TestGetWorker_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM workers WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetWorker(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListWorkers_WithFilters(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "pool_id", "technology", "host", "region", "status", "occupancy", "last_heartbeat_at"}).
		AddRow("w-1", "ws-1", "pool-1", "sidekiq", "host-1", "us-east-1", "busy", 0.75, now)
	mock.ExpectQuery("SELECT .+ FROM workers WHERE").
		WithArgs("pool-1", "busy").
		WillReturnRows(rows)

	workers, err := store.ListWorkers(context.Background(), domain.WorkerFilters{PoolID: "pool-1", Status: domain.WorkerStatusBusy})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(workers) != 1 {
		t.Fatalf("expected 1, got %d", len(workers))
	}
}

func TestListWorkersByPoolIDs_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "pool_id", "technology", "host", "region", "status", "occupancy", "last_heartbeat_at"}).
		AddRow("w-1", "ws-1", "pool-1", "sidekiq", "host-1", "us-east-1", "busy", 0.75, now).
		AddRow("w-2", "ws-1", "pool-2", "sidekiq", "host-2", "us-west-2", "idle", 0.1, now)
	mock.ExpectQuery("SELECT .+ FROM workers WHERE pool_id IN").
		WithArgs("pool-1", "pool-2").
		WillReturnRows(rows)

	workers, err := store.ListWorkersByPoolIDs(context.Background(), []string{"pool-1", "pool-2"}, "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(workers) != 2 {
		t.Fatalf("expected 2, got %d", len(workers))
	}
}

func TestListWorkersByPoolIDs_EmptyInput(t *testing.T) {
	store, _ := newMockStore(t)
	workers, err := store.ListWorkersByPoolIDs(context.Background(), nil, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if workers != nil {
		t.Fatalf("expected nil, got %v", workers)
	}
}

func TestUpsertWorkerPool_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO worker_pools").
		WithArgs("pool-1", "ws-1", "api-service", "sidekiq", "production", "us-east-1", 10, 8, "healthy").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertWorkerPool(context.Background(), domain.WorkerPool{
		ID: "pool-1", WorkspaceID: "ws-1", Service: "api-service",
		Technology: domain.TechnologySidekiq, Environment: "production",
		Region: "us-east-1", DesiredCapacity: 10, ActualCapacity: 8,
		Status: domain.WorkerPoolStatusHealthy,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertWorkerPool_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertWorkerPool(context.Background(), domain.WorkerPool{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetWorkerPool_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "service", "technology", "environment", "region", "desired_capacity", "actual_capacity", "status"}).
		AddRow("pool-1", "ws-1", "api-service", "sidekiq", "production", "us-east-1", 10, 8, "healthy")
	mock.ExpectQuery("SELECT .+ FROM worker_pools WHERE").WithArgs("pool-1").WillReturnRows(rows)

	p, err := store.GetWorkerPool(context.Background(), "pool-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if p.Service != "api-service" || p.Status != domain.WorkerPoolStatusHealthy {
		t.Fatalf("unexpected pool: %+v", p)
	}
}

func TestGetWorkerPool_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM worker_pools WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetWorkerPool(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListWorkerPools_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "service", "technology", "environment", "region", "desired_capacity", "actual_capacity", "status"}).
		AddRow("pool-1", "ws-1", "api", "sidekiq", "prod", "us-east-1", 10, 10, "healthy")
	mock.ExpectQuery("SELECT .+ FROM worker_pools ORDER BY").WillReturnRows(rows)

	pools, err := store.ListWorkerPools(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pools) != 1 {
		t.Fatalf("expected 1, got %d", len(pools))
	}
}
