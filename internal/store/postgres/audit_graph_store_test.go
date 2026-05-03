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
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func TestAppendAuditEntry_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO audit_entries").
		WithArgs("audit-1", "ws-1", "queue.created", "admin", "queue", "q-1",
			sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.AppendAuditEntry(context.Background(), domain.AuditEntry{
		ID: "audit-1", WorkspaceID: "ws-1", Action: "queue.created",
		Actor: "admin", TargetType: "queue", TargetID: "q-1",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
}

func TestAppendAuditEntry_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.AppendAuditEntry(context.Background(), domain.AuditEntry{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestListAuditEntries_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "action", "actor", "target_type", "target_id", "detail", "created_at"}).
		AddRow("audit-1", "ws-1", "queue.created", "admin", "queue", "q-1", []byte(`{"key":"val"}`), now)
	mock.ExpectQuery("SELECT .+ FROM audit_entries ORDER BY").WillReturnRows(rows)

	entries, err := store.ListAuditEntries(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1, got %d", len(entries))
	}
	if entries[0].Action != "queue.created" {
		t.Fatalf("unexpected action: %s", entries[0].Action)
	}
}

func TestListAuditEntriesFiltered_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "action", "actor", "target_type", "target_id", "detail", "created_at"}).
		AddRow("audit-1", "ws-1", "queue.updated", "admin", "queue", "q-1", []byte(`{}`), now)
	mock.ExpectQuery("SELECT .+ FROM audit_entries WHERE").
		WithArgs("queue", "q-1", 10).
		WillReturnRows(rows)

	entries, err := store.ListAuditEntriesFiltered(context.Background(), "queue", "q-1", 10)
	if err != nil {
		t.Fatalf("list filtered: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1, got %d", len(entries))
	}
}

func TestUpsertPolicy_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO policies").
		WithArgs("pol-1", "ws-1", "scale_up", "queue:*", "auto_approve", sqlmock.AnyArg(), 5).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertPolicy(context.Background(), domain.Policy{
		ID: "pol-1", WorkspaceID: "ws-1", ActionType: "scale_up",
		Scope: "queue:*", ApprovalMode: domain.ApprovalModeAutoApprove, MaxBatchSize: 5,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertPolicy_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertPolicy(context.Background(), domain.Policy{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestListPolicies_Success(t *testing.T) {
	store, mock := newMockStore(t)
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "action_type", "scope", "approval_mode", "conditions", "max_batch_size"}).
		AddRow("pol-1", "ws-1", "scale_up", "queue:*", "auto_approve", []byte(`{"min_score":0.5}`), 5)
	mock.ExpectQuery("SELECT .+ FROM policies ORDER BY").WillReturnRows(rows)

	policies, err := store.ListPolicies(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(policies) != 1 || policies[0].ApprovalMode != domain.ApprovalModeAutoApprove {
		t.Fatalf("unexpected policies: %+v", policies)
	}
}

func TestUpsertRemediationPlan_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO remediation_plans").
		WithArgs("rem-1", "ws-1", "inc-1", "high", "pending", "Scale workers",
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			"admin", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertRemediationPlan(context.Background(), domain.RemediationPlan{
		ID: "rem-1", WorkspaceID: "ws-1", IncidentID: "inc-1",
		RiskLevel: domain.RiskLevelHigh, Status: "pending",
		Summary: "Scale workers", CreatedBy: "admin",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertRemediationPlan_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertRemediationPlan(context.Background(), domain.RemediationPlan{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetRemediationPlan_Success(t *testing.T) {
	store, mock := newMockStore(t)
	now := time.Now().UTC()
	rows := sqlmock.NewRows([]string{"id", "workspace_id", "incident_id", "risk_level", "status", "summary",
		"required_approvals", "steps", "rollback", "evidence", "created_by", "created_at"}).
		AddRow("rem-1", "ws-1", "inc-1", "high", "pending", "Scale workers",
			[]byte(`["team-lead"]`), []byte(`[]`), []byte(`[]`), []byte(`[]`), "admin", now)
	mock.ExpectQuery("SELECT .+ FROM remediation_plans WHERE").WithArgs("rem-1").WillReturnRows(rows)

	plan, err := store.GetRemediationPlan(context.Background(), "rem-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if plan.Summary != "Scale workers" || plan.RiskLevel != domain.RiskLevelHigh {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestUpsertDeployment_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO deployments").
		WithArgs("dep-1", "ws-1", "api-service", "abc123", "production",
			sqlmock.AnyArg(), 0.95).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertDeployment(context.Background(), domain.Deployment{
		ID: "dep-1", WorkspaceID: "ws-1", Service: "api-service",
		SHA: "abc123", Environment: "production", Confidence: 0.95,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertDeployment_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertDeployment(context.Background(), domain.Deployment{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestUpsertOwner_Success(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectExec("INSERT INTO owners").
		WithArgs("own-1", "ws-1", "Platform", "#platform", "", "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := store.UpsertOwner(context.Background(), domain.Owner{
		ID: "own-1", WorkspaceID: "ws-1", TeamName: "Platform", SlackChannel: "#platform",
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
}

func TestUpsertOwner_EmptyID(t *testing.T) {
	store, _ := newMockStore(t)
	err := store.UpsertOwner(context.Background(), domain.Owner{ID: ""})
	if !errors.Is(err, storepkg.ErrEmptyID) {
		t.Fatalf("expected ErrEmptyID, got %v", err)
	}
}

func TestGetOwner_NotFound(t *testing.T) {
	store, mock := newMockStore(t)
	mock.ExpectQuery("SELECT .+ FROM owners WHERE").WithArgs("missing").
		WillReturnError(errors.New("sql: no rows in result set"))

	_, err := store.GetOwner(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestWrapErr_NilReturnsNil(t *testing.T) {
	if wrapErr(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestStoreClose_NilDB(t *testing.T) {
	s := &Store{db: nil}
	if err := s.Close(); err != nil {
		t.Fatalf("close nil db: %v", err)
	}
}
