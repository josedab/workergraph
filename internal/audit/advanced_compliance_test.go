// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newTestAdvancedGenerator(t *testing.T) *AdvancedReportGenerator {
	t.Helper()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now()
	entries := []domain.AuditEntry{
		{ID: "ae-1", Action: "policy.created", Actor: "admin", TargetType: "policy", TargetID: "p-1", CreatedAt: now.Add(-1 * time.Hour)},
		{ID: "ae-2", Action: "remediation.executed", Actor: "system", TargetType: "remediation", TargetID: "r-1", CreatedAt: now.Add(-30 * time.Minute)},
		{ID: "ae-3", Action: "incident.resolved", Actor: "ops", TargetType: "incident", TargetID: "i-1", CreatedAt: now.Add(-15 * time.Minute)},
	}
	for _, e := range entries {
		if err := s.AppendAuditEntry(ctx, e); err != nil {
			t.Fatalf("append audit entry: %v", err)
		}
	}
	return NewAdvancedReportGenerator(s, DefaultRetentionPolicy())
}

func TestAppendToHashChain_FirstEntry(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	entry := gen.AppendToHashChain("e-1", "create", "admin", now, "test detail")

	if entry.Sequence != 1 {
		t.Errorf("sequence = %d, want 1", entry.Sequence)
	}
	if entry.PrevHash != "genesis" {
		t.Errorf("prev hash = %s, want genesis", entry.PrevHash)
	}
	if entry.ContentHash == "" {
		t.Error("content hash should not be empty")
	}
	if entry.ChainHash == "" {
		t.Error("chain hash should not be empty")
	}
	if entry.EntryID != "e-1" {
		t.Errorf("entry ID = %s, want e-1", entry.EntryID)
	}
}

func TestAppendToHashChain_ChainLinks(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	e1 := gen.AppendToHashChain("e-1", "create", "admin", now, "first")
	e2 := gen.AppendToHashChain("e-2", "update", "admin", now.Add(time.Second), "second")
	e3 := gen.AppendToHashChain("e-3", "delete", "admin", now.Add(2*time.Second), "third")

	if e2.PrevHash != e1.ChainHash {
		t.Error("second entry prev hash should equal first entry chain hash")
	}
	if e3.PrevHash != e2.ChainHash {
		t.Error("third entry prev hash should equal second entry chain hash")
	}
	if e1.Sequence != 1 || e2.Sequence != 2 || e3.Sequence != 3 {
		t.Errorf("sequences = %d,%d,%d; want 1,2,3", e1.Sequence, e2.Sequence, e3.Sequence)
	}
}

func TestVerifyHashChain_ValidChain(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	gen.AppendToHashChain("e-1", "create", "admin", now, "first")
	gen.AppendToHashChain("e-2", "update", "admin", now, "second")
	gen.AppendToHashChain("e-3", "delete", "admin", now, "third")

	valid, count := gen.VerifyHashChain()
	if !valid {
		t.Error("chain should be valid")
	}
	if count != 3 {
		t.Errorf("verified count = %d, want 3", count)
	}
}

func TestVerifyHashChain_TamperedEntry(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	gen.AppendToHashChain("e-1", "create", "admin", now, "first")
	gen.AppendToHashChain("e-2", "update", "admin", now, "second")

	// Tamper with the chain
	gen.mu.Lock()
	gen.hashChain[1].ChainHash = "tampered-hash"
	gen.mu.Unlock()

	valid, idx := gen.VerifyHashChain()
	if valid {
		t.Error("tampered chain should be invalid")
	}
	if idx != 1 {
		t.Errorf("tampered index = %d, want 1", idx)
	}
}

func TestVerifyHashChain_EmptyChain(t *testing.T) {
	gen := newTestAdvancedGenerator(t)

	valid, count := gen.VerifyHashChain()
	if !valid {
		t.Error("empty chain should be valid")
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}

func TestRunScheduler_ContextCancel(t *testing.T) {
	gen := newTestAdvancedGenerator(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- gen.RunScheduler(ctx) }()

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("RunScheduler did not stop after context cancel")
	}
}

func TestGenerateOnDemand(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	report, err := gen.GenerateOnDemand(context.Background(), FrameworkSOC2, now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatalf("GenerateOnDemand: %v", err)
	}
	if report.ID == "" {
		t.Error("report ID should not be empty")
	}
	if report.Framework != FrameworkSOC2 {
		t.Errorf("framework = %s, want soc2", report.Framework)
	}

	// Should be stored in reports list
	reports := gen.ListReports()
	if len(reports) != 1 {
		t.Fatalf("expected 1 report, got %d", len(reports))
	}
}

func TestExportHTML_ValidReport(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	report, err := gen.GenerateOnDemand(context.Background(), FrameworkSOC2, now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatalf("GenerateOnDemand: %v", err)
	}

	var buf bytes.Buffer
	if err := gen.ExportHTML(report, &buf); err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}

	html := buf.String()
	if !strings.Contains(html, "<!DOCTYPE html>") {
		t.Error("output should contain HTML doctype")
	}
	if !strings.Contains(html, report.Title) {
		t.Error("output should contain report title")
	}
}

func TestChainOfCustody_FiltersByID(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	now := time.Now()

	gen.AppendToHashChain("target-1", "create", "admin", now, "created")
	gen.AppendToHashChain("target-2", "update", "admin", now, "updated")
	gen.AppendToHashChain("target-1", "resolve", "ops", now, "resolved")

	chain := gen.ChainOfCustody("target-1")
	if len(chain) != 2 {
		t.Fatalf("expected 2 entries for target-1, got %d", len(chain))
	}
	for _, entry := range chain {
		if entry.EntryID != "target-1" {
			t.Errorf("entry ID = %s, want target-1", entry.EntryID)
		}
	}
}

func TestChainOfCustody_NoMatch(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	gen.AppendToHashChain("e-1", "create", "admin", time.Now(), "test")

	chain := gen.ChainOfCustody("nonexistent")
	if len(chain) != 0 {
		t.Errorf("expected 0 entries for nonexistent, got %d", len(chain))
	}
}

func TestGetHashChain_ReturnsCopy(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	gen.AppendToHashChain("e-1", "create", "admin", time.Now(), "test")

	chain := gen.GetHashChain()
	if len(chain) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(chain))
	}
	// Modify returned copy should not affect internal state
	chain[0].ChainHash = "modified"
	internal := gen.GetHashChain()
	if internal[0].ChainHash == "modified" {
		t.Error("GetHashChain should return a copy")
	}
}

func TestListReports_SortedByDate(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	ctx := context.Background()
	now := time.Now()

	gen.GenerateOnDemand(ctx, FrameworkSOC2, now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	gen.GenerateOnDemand(ctx, FrameworkISO27001, now.Add(-24*time.Hour), now)

	reports := gen.ListReports()
	if len(reports) != 2 {
		t.Fatalf("expected 2 reports, got %d", len(reports))
	}
	if reports[0].GeneratedAt.Before(reports[1].GeneratedAt) {
		t.Error("reports should be sorted newest first")
	}
}

func TestGetReport_Exists(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	report, _ := gen.GenerateOnDemand(context.Background(), FrameworkSOC2, time.Now().Add(-time.Hour), time.Now())

	found, ok := gen.GetReport(report.ID)
	if !ok {
		t.Fatal("report should be found")
	}
	if found.ID != report.ID {
		t.Errorf("report ID = %s, want %s", found.ID, report.ID)
	}
}

func TestGetReport_NotFound(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	_, ok := gen.GetReport("nonexistent")
	if ok {
		t.Error("nonexistent report should not be found")
	}
}

func TestAddSchedule(t *testing.T) {
	gen := newTestAdvancedGenerator(t)
	gen.AddSchedule(ScheduleConfig{Enabled: true, Schedule: "daily", Framework: FrameworkSOC2})
	gen.AddSchedule(ScheduleConfig{Enabled: false, Schedule: "weekly", Framework: FrameworkISO27001})

	gen.mu.RLock()
	count := len(gen.schedules)
	gen.mu.RUnlock()

	if count != 2 {
		t.Errorf("expected 2 schedules, got %d", count)
	}
}
