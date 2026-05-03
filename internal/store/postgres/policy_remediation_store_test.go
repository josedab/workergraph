// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func TestUpsertPolicy_DBError(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO policies").
		WillReturnError(errors.New("connection refused"))

	err := store.UpsertPolicy(context.Background(), domain.Policy{ID: "pol-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListRemediationPlans_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "incident_id", "risk_level", "status", "summary",
		"required_approvals", "steps", "rollback", "evidence", "created_by", "created_at"}).
		AddRow("rem-1", "ws-1", "inc-1", "high", "pending", "Scale",
			[]byte(`[]`), []byte(`[]`), []byte(`[]`), []byte(`[]`), "admin", currentUTC())
	mock.ExpectQuery("SELECT .+ FROM remediation_plans ORDER BY").WillReturnRows(rows)

	plans, err := store.ListRemediationPlans(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("expected 1, got %d", len(plans))
	}
}

func TestGetRemediationPlan_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM remediation_plans WHERE").WithArgs("missing").
		WillReturnError(storepkg.ErrNotFound)

	_, err := store.GetRemediationPlan(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListDeployments_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "service", "sha", "environment", "deployed_at", "confidence"}).
		AddRow("dep-1", "ws-1", "api", "abc123", "prod", currentUTC(), 0.95)
	mock.ExpectQuery("SELECT .+ FROM deployments ORDER BY").WillReturnRows(rows)

	deps, err := store.ListDeployments(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(deps) != 1 {
		t.Fatalf("expected 1, got %d", len(deps))
	}
}

func TestListOwners_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "team_name", "slack_channel", "service_catalog_ref", "runbook_url"}).
		AddRow("own-1", "ws-1", "Platform", "#platform", "", "")
	mock.ExpectQuery("SELECT .+ FROM owners ORDER BY").WillReturnRows(rows)

	owners, err := store.ListOwners(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(owners) != 1 || owners[0].TeamName != "Platform" {
		t.Fatalf("unexpected owners: %+v", owners)
	}
}
