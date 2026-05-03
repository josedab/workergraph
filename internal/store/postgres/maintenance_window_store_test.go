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

func TestUpsertMaintenanceWindow_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	mock.ExpectExec("INSERT INTO maintenance_windows").
		WithArgs("mw-1", "ws-1", "Deploy window", "Scheduled deploy",
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			"", true, 50, "admin@test.com", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{
		ID: "mw-1", WorkspaceID: "ws-1", Title: "Deploy window",
		Description: "Scheduled deploy", StartTime: now, EndTime: now.Add(2 * time.Hour),
		QueueIDs: []string{"q-1"}, Environments: []string{"prod"},
		SuppressAlerts: true, ScaleDownPct: 50, CreatedBy: "admin@test.com",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertMaintenanceWindow_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertMaintenanceWindow(context.Background(), domain.MaintenanceWindow{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetMaintenanceWindow_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "title", "description", "start_time", "end_time",
		"queue_ids", "environments", "recurrence", "suppress_alerts", "scale_down_pct",
		"created_by", "created_at", "updated_at"}).
		AddRow("mw-1", "ws-1", "Deploy", "desc", now, now.Add(2*time.Hour),
			[]byte(`["q-1"]`), []byte(`["prod"]`), "", true, 50, "admin", now, now)
	mock.ExpectQuery("SELECT .+ FROM maintenance_windows WHERE").WithArgs("mw-1").WillReturnRows(rows)

	mw, err := store.GetMaintenanceWindow(context.Background(), "mw-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if mw.Title != "Deploy" || !mw.SuppressAlerts {
		t.Fatalf("unexpected mw: %+v", mw)
	}
}

func TestGetMaintenanceWindow_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM maintenance_windows WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetMaintenanceWindow(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteMaintenanceWindow_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("DELETE FROM maintenance_windows WHERE").WithArgs("mw-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.DeleteMaintenanceWindow(context.Background(), "mw-1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestDeleteMaintenanceWindow_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("DELETE FROM maintenance_windows WHERE").WithArgs("missing").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := store.DeleteMaintenanceWindow(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListMaintenanceWindows_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "title", "description", "start_time", "end_time",
		"queue_ids", "environments", "recurrence", "suppress_alerts", "scale_down_pct",
		"created_by", "created_at", "updated_at"}).
		AddRow("mw-1", "ws-1", "Deploy", "desc", now, now.Add(time.Hour), []byte(`[]`), []byte(`[]`), "", false, 0, "admin", now, now)
	mock.ExpectQuery("SELECT .+ FROM maintenance_windows ORDER BY").WillReturnRows(rows)

	mws, err := store.ListMaintenanceWindows(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(mws) != 1 {
		t.Fatalf("expected 1, got %d", len(mws))
	}
}

func TestListActiveWindows_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "title", "description", "start_time", "end_time",
		"queue_ids", "environments", "recurrence", "suppress_alerts", "scale_down_pct",
		"created_by", "created_at", "updated_at"}).
		AddRow("mw-1", "ws-1", "Active", "desc", now.Add(-time.Hour), now.Add(time.Hour), []byte(`[]`), []byte(`[]`), "", false, 0, "admin", now, now)
	mock.ExpectQuery("SELECT .+ FROM maintenance_windows WHERE").WithArgs(sqlmock.AnyArg()).WillReturnRows(rows)

	mws, err := store.ListActiveWindows(context.Background(), now)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(mws) != 1 {
		t.Fatalf("expected 1, got %d", len(mws))
	}
}
