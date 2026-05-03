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

func TestUpsertSLO_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO slos").
		WithArgs("slo-1", "ws-1", "q-1", "latency-p99", "99th percentile latency", "latency_p99", 0.99, "30d",
			sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertSLO(context.Background(), domain.SLO{
		ID: "slo-1", WorkspaceID: "ws-1", QueueID: "q-1",
		Name: "latency-p99", Description: "99th percentile latency",
		Metric: "latency_p99", Target: 0.99, Window: "30d",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertSLO_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertSLO(context.Background(), domain.SLO{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetSLO_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "queue_id", "name", "description", "metric", "target", "window", "created_at", "updated_at"}).
		AddRow("slo-1", "ws-1", "q-1", "latency-p99", "desc", "latency_p99", 0.99, "30d", now, now)
	mock.ExpectQuery("SELECT .+ FROM slos WHERE").WithArgs("slo-1").WillReturnRows(rows)

	slo, err := store.GetSLO(context.Background(), "slo-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if slo.Name != "latency-p99" || slo.Target != 0.99 {
		t.Fatalf("unexpected slo: %+v", slo)
	}
}

func TestGetSLO_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM slos WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetSLO(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListSLOs_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "queue_id", "name", "description", "metric", "target", "window", "created_at", "updated_at"}).
		AddRow("slo-1", "ws-1", "q-1", "lat", "d", "lat", 0.99, "7d", now, now).
		AddRow("slo-2", "ws-1", "q-2", "thr", "d", "thr", 0.95, "30d", now, now)
	mock.ExpectQuery("SELECT .+ FROM slos ORDER BY").WillReturnRows(rows)

	slos, err := store.ListSLOs(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(slos) != 2 {
		t.Fatalf("expected 2, got %d", len(slos))
	}
}

func TestDeleteSLO_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("DELETE FROM slos WHERE").WithArgs("slo-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.DeleteSLO(context.Background(), "slo-1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestDeleteSLO_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("DELETE FROM slos WHERE").WithArgs("missing").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := store.DeleteSLO(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
