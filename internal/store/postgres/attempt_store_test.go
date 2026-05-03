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

func TestUpsertAttempt_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	mock.ExpectExec("INSERT INTO attempts").
		WithArgs("a-1", "ws-1", "j-1", "w-1", 1, "running", sqlmock.AnyArg(), nil, "", "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertAttempt(context.Background(), domain.Attempt{
		ID: "a-1", WorkspaceID: "ws-1", JobID: "j-1", WorkerID: "w-1",
		Number: 1, Status: domain.AttemptStatusRunning, StartedAt: now,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertAttempt_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertAttempt(context.Background(), domain.Attempt{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestUpsertAttempt_WithEndedAt(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	ended := now.Add(5 * time.Minute)
	mock.ExpectExec("INSERT INTO attempts").
		WithArgs("a-1", "ws-1", "j-1", "w-1", 1, "succeeded", sqlmock.AnyArg(), &ended, "", "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertAttempt(context.Background(), domain.Attempt{
		ID: "a-1", WorkspaceID: "ws-1", JobID: "j-1", WorkerID: "w-1",
		Number: 1, Status: domain.AttemptStatusSucceeded,
		StartedAt: now, EndedAt: ended,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestGetAttempt_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	ended := now.Add(5 * time.Minute)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "job_id", "worker_id", "number", "status", "started_at", "ended_at", "failure_reason", "dependency"}).
		AddRow("a-1", "ws-1", "j-1", "w-1", 1, "succeeded", now, &ended, "", "")
	mock.ExpectQuery("SELECT .+ FROM attempts WHERE").WithArgs("a-1").WillReturnRows(rows)

	a, err := store.GetAttempt(context.Background(), "a-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if a.Status != domain.AttemptStatusSucceeded || a.Number != 1 {
		t.Fatalf("unexpected attempt: %+v", a)
	}
	if a.EndedAt.IsZero() {
		t.Fatal("expected EndedAt to be set")
	}
}

func TestGetAttempt_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM attempts WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetAttempt(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListAttempts_ByJobID(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "job_id", "worker_id", "number", "status", "started_at", "ended_at", "failure_reason", "dependency"}).
		AddRow("a-1", "ws-1", "j-1", "w-1", 1, "completed", now, nil, "", "")
	mock.ExpectQuery("SELECT .+ FROM attempts").
		WithArgs("j-1").
		WillReturnRows(rows)

	attempts, err := store.ListAttempts(context.Background(), domain.JobFilters{JobID: "j-1"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(attempts) != 1 {
		t.Fatalf("expected 1, got %d", len(attempts))
	}
}

func TestListAttempts_CancelledContext(t *testing.T) {
	store, _ := newMockStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := store.ListAttempts(ctx, domain.JobFilters{})
	if err == nil {
		t.Fatal("expected context error")
	}
}
