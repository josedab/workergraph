// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		entry   domain.AuditEntry
		wantErr bool
	}{
		{
			name: "valid entry",
			entry: domain.AuditEntry{
				ID: "ae-1", Action: "remediation.created", Actor: "operator@example.com",
				TargetType: "remediation_plan", TargetID: "rp-1", CreatedAt: time.Now(),
			},
			wantErr: false,
		},
		{
			name:    "missing id",
			entry:   domain.AuditEntry{Action: "remediation.created", Actor: "op", TargetType: "plan", TargetID: "rp-1"},
			wantErr: true,
		},
		{
			name:    "missing action",
			entry:   domain.AuditEntry{ID: "ae-1", Actor: "op", TargetType: "plan", TargetID: "rp-1"},
			wantErr: true,
		},
		{
			name:    "unknown action",
			entry:   domain.AuditEntry{ID: "ae-1", Action: "invalid.action", Actor: "op", TargetType: "plan", TargetID: "rp-1"},
			wantErr: true,
		},
		{
			name:    "missing actor",
			entry:   domain.AuditEntry{ID: "ae-1", Action: "remediation.created", TargetType: "plan", TargetID: "rp-1"},
			wantErr: true,
		},
		{
			name:    "missing target_type",
			entry:   domain.AuditEntry{ID: "ae-1", Action: "remediation.created", Actor: "op", TargetID: "rp-1"},
			wantErr: true,
		},
		{
			name:    "missing target_id",
			entry:   domain.AuditEntry{ID: "ae-1", Action: "remediation.created", Actor: "op", TargetType: "plan"},
			wantErr: true,
		},
		{
			name:    "multiple errors",
			entry:   domain.AuditEntry{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := Validate(tt.entry)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewEntry(t *testing.T) {
	entry := NewEntry("ae-1", "remediation.created", "op@test.com", "plan", "rp-1", map[string]interface{}{"key": "value"})
	if entry.ID != "ae-1" {
		t.Errorf("expected id ae-1, got %s", entry.ID)
	}
	if entry.Action != "remediation.created" {
		t.Errorf("expected action remediation.created, got %s", entry.Action)
	}
	if entry.CreatedAt.IsZero() {
		t.Error("expected non-zero CreatedAt")
	}
	if entry.Detail["key"] != "value" {
		t.Error("expected detail key=value")
	}
}

func TestFilterByAction(t *testing.T) {
	entries := []domain.AuditEntry{
		{ID: "1", Action: "remediation.created"},
		{ID: "2", Action: "remediation.approved"},
		{ID: "3", Action: "remediation.created"},
	}
	result := FilterByAction(entries, "remediation.created")
	if len(result) != 2 {
		t.Errorf("expected 2 entries, got %d", len(result))
	}

	result = FilterByAction(entries, "nonexistent")
	if len(result) != 0 {
		t.Errorf("expected 0 entries, got %d", len(result))
	}

	result = FilterByAction(nil, "remediation.created")
	if len(result) != 0 {
		t.Errorf("expected 0 entries for nil input, got %d", len(result))
	}
}

func TestFilterByActor(t *testing.T) {
	entries := []domain.AuditEntry{
		{ID: "1", Actor: "alice"},
		{ID: "2", Actor: "bob"},
		{ID: "3", Actor: "alice"},
	}
	result := FilterByActor(entries, "alice")
	if len(result) != 2 {
		t.Errorf("expected 2 entries, got %d", len(result))
	}
}

func TestValidActions(t *testing.T) {
	if len(ValidActions) == 0 {
		t.Fatal("ValidActions should not be empty")
	}
	for _, action := range ValidActions {
		if !isValidAction(action) {
			t.Errorf("expected %q to be valid", action)
		}
	}
	if isValidAction("bogus") {
		t.Error("expected bogus to be invalid")
	}
}
