// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package playbook

import (
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestMatches_TableDriven(t *testing.T) {
	tests := []struct {
		name     string
		trigger  Trigger
		incident domain.Incident
		want     bool
	}{
		{
			name:     "matching incident type",
			trigger:  Trigger{IncidentType: "retry_storm"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm},
			want:     true,
		},
		{
			name:     "mismatched incident type",
			trigger:  Trigger{IncidentType: "retry_storm"},
			incident: domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			want:     false,
		},
		{
			name:     "severity at-least passes for higher severity",
			trigger:  Trigger{IncidentType: "retry_storm", MinSeverity: "sev3"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV1},
			want:     true,
		},
		{
			name:     "severity at-least blocks low severity",
			trigger:  Trigger{IncidentType: "retry_storm", MinSeverity: "sev2"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV4},
			want:     false,
		},
		{
			name:     "queue pattern matches",
			trigger:  Trigger{IncidentType: "retry_storm", QueuePattern: "payment"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, QueueIDs: []string{"payment-queue"}},
			want:     true,
		},
		{
			name:     "queue pattern no match",
			trigger:  Trigger{IncidentType: "retry_storm", QueuePattern: "payment"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, QueueIDs: []string{"email-queue"}},
			want:     false,
		},
		{
			name:     "empty triggers match everything",
			trigger:  Trigger{},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV1},
			want:     true,
		},
		{
			name:     "multiple queue IDs one matches",
			trigger:  Trigger{IncidentType: "retry_storm", QueuePattern: "email"},
			incident: domain.Incident{IncType: domain.IncidentTypeRetryStorm, QueueIDs: []string{"payment-q", "email-q"}},
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pb := &Playbook{Trigger: tt.trigger}
			if got := pb.Matches(tt.incident); got != tt.want {
				t.Errorf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetExecution(t *testing.T) {
	engine := NewEngine(nil)
	pb, _ := Parse([]byte(testPlaybookYAML))
	engine.Register(pb)

	// Run an execution
	inc := domain.Incident{
		ID: "inc-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q1"},
	}
	execs, _ := engine.Evaluate(t.Context(), inc)
	if len(execs) == 0 {
		t.Fatal("expected at least 1 execution")
	}

	t.Run("existing ID found", func(t *testing.T) {
		got, err := engine.GetExecution(execs[0].ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.ID != execs[0].ID {
			t.Errorf("got ID %s, want %s", got.ID, execs[0].ID)
		}
	})

	t.Run("unknown ID returns error", func(t *testing.T) {
		_, err := engine.GetExecution("nonexistent")
		if err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestParse_EdgeCases(t *testing.T) {
	t.Run("invalid YAML", func(t *testing.T) {
		_, err := Parse([]byte("{{invalid yaml"))
		if err == nil {
			t.Fatal("expected error for invalid YAML")
		}
	})

	t.Run("missing required fields", func(t *testing.T) {
		pb, err := Parse([]byte("name: test\n"))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if err := pb.Validate(); err == nil {
			t.Error("expected validation error for missing trigger and actions")
		}
	})

	t.Run("valid minimal playbook", func(t *testing.T) {
		yaml := `
name: minimal
trigger:
  incident_type: retry_storm
actions:
  - type: pause_queue
`
		pb, err := Parse([]byte(yaml))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if err := pb.Validate(); err != nil {
			t.Errorf("validate: %v", err)
		}
	})
}
