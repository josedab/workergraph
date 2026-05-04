// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"testing"
)

func TestUsageMeter_RecordAndGet(t *testing.T) {
	meter := NewUsageMeter()
	meter.RecordEvents("ws-1", 100)
	meter.RecordEvents("ws-1", 50)

	usage, ok := meter.GetUsage("ws-1")
	if !ok {
		t.Fatal("expected usage record")
	}
	if usage.EventsThisMonth != 150 {
		t.Errorf("expected 150 events, got %d", usage.EventsThisMonth)
	}
}

func TestUsageMeter_ResetMonthly(t *testing.T) {
	meter := NewUsageMeter()
	meter.RecordEvents("ws-1", 100)
	meter.ResetMonthlyCounters()

	usage, ok := meter.GetUsage("ws-1")
	if !ok {
		t.Fatal("expected usage record")
	}
	if usage.EventsThisMonth != 0 {
		t.Errorf("expected 0 after reset, got %d", usage.EventsThisMonth)
	}
}

func TestTenantIsolationVerifier(t *testing.T) {
	cp := New(nil)
	result, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "test-ws",
		OwnerEmail:    "test@example.com",
		PlanID:        "free",
	})
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}

	verifier := NewTenantIsolationVerifier(cp)
	report := verifier.VerifyWorkspace(result.WorkspaceID)

	if !report.TokensValid {
		t.Error("expected tokens to be valid")
	}
	if !report.SubscriptionOK {
		t.Error("expected subscription to be OK")
	}
	if !report.UsageWithinPlan {
		t.Error("expected usage within plan")
	}
	if len(report.Issues) > 0 {
		t.Errorf("expected no issues, got: %v", report.Issues)
	}
}

func TestAdminDashboard(t *testing.T) {
	cp := New(nil)
	cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "ws-a",
		OwnerEmail:    "a@example.com",
		PlanID:        "pro",
	})
	cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "ws-b",
		OwnerEmail:    "b@example.com",
		PlanID:        "free",
	})

	meter := NewUsageMeter()
	dashboard := NewAdminDashboard(cp, meter)
	data := dashboard.Generate()

	if data.TotalWorkspaces != 2 {
		t.Errorf("expected 2 workspaces, got %d", data.TotalWorkspaces)
	}
	if data.TotalUsers != 2 {
		t.Errorf("expected 2 users, got %d", data.TotalUsers)
	}
	if data.RevenueEstimate != 49 {
		t.Errorf("expected $49 revenue (pro only), got %.0f", data.RevenueEstimate)
	}
}
