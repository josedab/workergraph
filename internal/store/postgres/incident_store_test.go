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

func TestUpsertIncident_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO incidents").
		WithArgs("inc-1", "ws-1", "retry_storm", "sev2", "active",
			sqlmock.AnyArg(), sqlmock.AnyArg(), nil, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertIncident(context.Background(), domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertIncident_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertIncident(context.Background(), domain.Incident{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetIncident_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "inc_type", "severity", "status", "queue_ids", "first_seen_at", "resolved_at", "findings"}).
		AddRow("inc-1", "ws-1", "retry_storm", "sev2", "active", []byte(`["q-1"]`), now, nil, []byte(`[]`))
	mock.ExpectQuery("SELECT .+ FROM incidents WHERE").WithArgs("inc-1").WillReturnRows(rows)

	inc, err := store.GetIncident(context.Background(), "inc-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if inc.Severity != domain.IncidentSeveritySEV2 || inc.Status != domain.IncidentStatusActive {
		t.Fatalf("unexpected incident: %+v", inc)
	}
	if len(inc.QueueIDs) != 1 || inc.QueueIDs[0] != "q-1" {
		t.Fatalf("unexpected queue_ids: %v", inc.QueueIDs)
	}
}

func TestGetIncident_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM incidents WHERE").WithArgs("missing").
		WillReturnError(sql.ErrNoRows)

	_, err := store.GetIncident(context.Background(), "missing")
	if !errors.Is(err, storepkg.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestListIncidents_WithFilters(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "inc_type", "severity", "status", "queue_ids", "first_seen_at", "resolved_at", "findings"}).
		AddRow("inc-1", "ws-1", "backlog_spike", "sev1", "active", []byte(`["q-1"]`), now, nil, []byte(`[]`))
	mock.ExpectQuery("SELECT .+ FROM incidents WHERE").
		WithArgs("active", "sev1").
		WillReturnRows(rows)

	incidents, err := store.ListIncidents(context.Background(), domain.IncidentFilters{
		Status: domain.IncidentStatusActive, Severity: domain.IncidentSeveritySEV1,
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(incidents) != 1 {
		t.Fatalf("expected 1, got %d", len(incidents))
	}
}

func TestUpsertIncident_WithResolvedAt(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	resolved := now.Add(time.Hour)
	mock.ExpectExec("INSERT INTO incidents").
		WithArgs("inc-1", "ws-1", "retry_storm", "sev2", "resolved",
			sqlmock.AnyArg(), sqlmock.AnyArg(), &resolved, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertIncident(context.Background(), domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusResolved,
		QueueIDs: []string{"q-1"}, FirstSeenAt: now, ResolvedAt: resolved,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}
