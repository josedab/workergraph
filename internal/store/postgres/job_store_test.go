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

func TestUpsertJob_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO jobs").
		WithArgs("j-1", "ws-1", "q-1", "OrderProcessor", "pending", "", "",
			sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertJob(context.Background(), domain.Job{
		ID: "j-1", WorkspaceID: "ws-1", QueueID: "q-1",
		JobType: "OrderProcessor", Status: domain.JobStatusPending,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertJob_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertJob(context.Background(), domain.Job{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestUpsertJob_CancelledContext(t *testing.T) {
	store, _ := newMockStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.UpsertJob(ctx, domain.Job{ID: "j-1"})
	if err == nil {
		t.Fatal("expected context error")
	}
}

func TestGetJob_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "queue_id", "job_type", "status",
		"correlation_id", "payload_classification", "created_at", "updated_at"}).
		AddRow("j-1", "ws-1", "q-1", "OrderProcessor", "succeeded", "corr-1", "pii", now, now)
	mock.ExpectQuery("SELECT .+ FROM jobs WHERE").WithArgs("j-1").WillReturnRows(rows)

	j, err := store.GetJob(context.Background(), "j-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if j.JobType != "OrderProcessor" || j.Status != domain.JobStatusSucceeded {
		t.Fatalf("unexpected job: %+v", j)
	}
}

func TestGetJob_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM jobs WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetJob(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListJobs_WithFilters(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "queue_id", "job_type", "status",
		"correlation_id", "payload_classification", "created_at", "updated_at"}).
		AddRow("j-1", "ws-1", "q-1", "OrderProcessor", "pending", "", "", now, now)
	mock.ExpectQuery("SELECT .+ FROM jobs WHERE").
		WithArgs("q-1", "pending").
		WillReturnRows(rows)

	jobs, err := store.ListJobs(context.Background(), domain.JobFilters{QueueID: "q-1", Status: domain.JobStatusPending})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
}

func TestListJobs_DBError(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM jobs WHERE").
		WillReturnError(errors.New("connection lost"))

	_, err := store.ListJobs(context.Background(), domain.JobFilters{})
	if err == nil {
		t.Fatal("expected error")
	}
}
