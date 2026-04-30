// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestReportGenerator_GenerateSOC2Report(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()

	// Populate audit entries
	now := time.Now()
	entries := []domain.AuditEntry{
		{ID: "ae-1", Action: "policy.created", Actor: "admin", TargetType: "policy", TargetID: "p-1", CreatedAt: now.Add(-1 * time.Hour)},
		{ID: "ae-2", Action: "remediation.created", Actor: "system", TargetType: "remediation", TargetID: "r-1", CreatedAt: now.Add(-30 * time.Minute)},
		{ID: "ae-3", Action: "remediation.approved", Actor: "admin", TargetType: "remediation", TargetID: "r-1", CreatedAt: now.Add(-20 * time.Minute)},
		{ID: "ae-4", Action: "remediation.executed", Actor: "system", TargetType: "remediation", TargetID: "r-1", CreatedAt: now.Add(-10 * time.Minute)},
	}
	for _, e := range entries {
		s.AppendAuditEntry(ctx, e)
	}

	gen := NewReportGenerator(s)
	report, err := gen.GenerateReport(ctx, FrameworkSOC2, now.Add(-2*time.Hour), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.Framework != FrameworkSOC2 {
		t.Fatalf("expected SOC2 framework, got %s", report.Framework)
	}
	if report.TotalControls != 4 {
		t.Fatalf("expected 4 controls, got %d", report.TotalControls)
	}
	if report.PassedControls == 0 {
		t.Fatal("expected some passed controls")
	}
	if report.ComplianceRate <= 0 {
		t.Fatal("expected positive compliance rate")
	}
	if len(report.Evidence) != 4 {
		t.Fatalf("expected 4 evidence items, got %d", len(report.Evidence))
	}
}

func TestReportGenerator_GenerateISO27001Report(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now()

	s.AppendAuditEntry(ctx, domain.AuditEntry{
		ID: "ae-1", Action: "policy.created", Actor: "admin",
		TargetType: "policy", TargetID: "p-1", CreatedAt: now,
	})

	gen := NewReportGenerator(s)
	report, err := gen.GenerateReport(ctx, FrameworkISO27001, now.Add(-1*time.Hour), now.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.Framework != FrameworkISO27001 {
		t.Fatalf("expected ISO27001 framework, got %s", report.Framework)
	}
}

func TestReportGenerator_UnknownFramework(t *testing.T) {
	s := memory.NewStore()
	gen := NewReportGenerator(s)
	_, err := gen.GenerateReport(context.Background(), "unknown", time.Now(), time.Now())
	if err == nil {
		t.Fatal("expected error for unknown framework")
	}
}

func TestReportGenerator_ExportCSV(t *testing.T) {
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now()

	s.AppendAuditEntry(ctx, domain.AuditEntry{
		ID: "ae-1", Action: "policy.created", Actor: "admin",
		TargetType: "policy", TargetID: "p-1", CreatedAt: now,
	})

	gen := NewReportGenerator(s)
	report, err := gen.GenerateReport(ctx, FrameworkSOC2, now.Add(-1*time.Hour), now.Add(1*time.Hour))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var buf bytes.Buffer
	if err := gen.ExportCSV(report, &buf); err != nil {
		t.Fatalf("CSV export failed: %v", err)
	}

	csv := buf.String()
	if !bytes.Contains([]byte(csv), []byte("Control ID")) {
		t.Fatal("expected CSV header")
	}
	if !bytes.Contains([]byte(csv), []byte("CC6.1")) {
		t.Fatal("expected SOC2 control in CSV")
	}
}

func TestReportGenerator_ListFrameworks(t *testing.T) {
	s := memory.NewStore()
	gen := NewReportGenerator(s)
	frameworks := gen.ListFrameworks()
	if len(frameworks) != 2 {
		t.Fatalf("expected 2 frameworks, got %d", len(frameworks))
	}
}
