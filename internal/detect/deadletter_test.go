// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestDeadLetterSurgeDetector_SeverityThresholds(t *testing.T) {
	t.Parallel()
	threshold := 10
	detector := NewDeadLetterSurgeDetector(nil, threshold)

	tests := []struct {
		name     string
		count    int
		wantSev  domain.IncidentSeverity
		wantFire bool
	}{
		{"below threshold", 5, "", false},
		{"at threshold", 10, domain.IncidentSeveritySEV3, true},
		{"2x threshold SEV2", 20, domain.IncidentSeveritySEV2, true},
		{"4x threshold SEV1", 40, domain.IncidentSeveritySEV1, true},
		{"3x threshold still SEV2", 30, domain.IncidentSeveritySEV2, true},
		{"zero count", 0, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := &Snapshot{
				Queues: []domain.Queue{{
					ID:             "q-1",
					Name:           "payments",
					WorkspaceID:    "ws-1",
					SourceMetadata: map[string]interface{}{"dead_lettered_count": tt.count},
				}},
			}
			incidents, err := detector.Detect(context.Background(), snapshot)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantFire {
				if len(incidents) != 1 {
					t.Fatalf("expected 1 incident, got %d", len(incidents))
				}
				if incidents[0].Severity != tt.wantSev {
					t.Fatalf("expected severity %s, got %s", tt.wantSev, incidents[0].Severity)
				}
			} else {
				if len(incidents) != 0 {
					t.Fatalf("expected no incidents, got %d", len(incidents))
				}
			}
		})
	}
}

func TestDeadLetterSurgeDetector_TypeAssertionChain(t *testing.T) {
	t.Parallel()
	detector := NewDeadLetterSurgeDetector(nil, 5)

	tests := []struct {
		name  string
		value interface{}
		want  int
	}{
		{"int", 10, 10},
		{"int32", int32(10), 10},
		{"int64", int64(10), 10},
		{"float64", float64(10.7), 10},
		{"float32", float32(10.3), 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := &Snapshot{
				Queues: []domain.Queue{{
					ID:             "q-1",
					WorkspaceID:    "ws-1",
					SourceMetadata: map[string]interface{}{"dead_lettered_count": tt.value},
				}},
			}
			incidents, err := detector.Detect(context.Background(), snapshot)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(incidents) != 1 {
				t.Fatalf("expected 1 incident for value %v (%T), got %d", tt.value, tt.value, len(incidents))
			}
		})
	}
}

func TestDeadLetterSurgeDetector_KeyFallback(t *testing.T) {
	t.Parallel()
	detector := NewDeadLetterSurgeDetector(nil, 5)

	tests := []struct {
		name string
		key  string
	}{
		{"dead_lettered_count", "dead_lettered_count"},
		{"dead_letter_count", "dead_letter_count"},
		{"dead_letter_jobs", "dead_letter_jobs"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := &Snapshot{
				Queues: []domain.Queue{{
					ID:             "q-1",
					WorkspaceID:    "ws-1",
					SourceMetadata: map[string]interface{}{tt.key: 20},
				}},
			}
			incidents, err := detector.Detect(context.Background(), snapshot)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(incidents) != 1 {
				t.Fatalf("expected 1 incident for key %s, got %d", tt.key, len(incidents))
			}
		})
	}
}

func TestDeadLetterSurgeDetector_EmptyJobStore(t *testing.T) {
	t.Parallel()
	store := memory.NewStore()
	detector := NewDeadLetterSurgeDetector(store, 10)

	snapshot := &Snapshot{
		Queues: []domain.Queue{{ID: "q-1", WorkspaceID: "ws-1"}},
	}
	incidents, err := detector.Detect(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(incidents) != 0 {
		t.Fatalf("expected 0 incidents from empty job store, got %d", len(incidents))
	}
}

func TestDeadLetterSurgeDetector_JobStorePath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := memory.NewStore()

	// Add dead-lettered jobs
	for i := 0; i < 15; i++ {
		store.UpsertJob(ctx, domain.Job{
			ID:      fmt.Sprintf("job-%d", i),
			QueueID: "q-1",
			Status:  domain.JobStatusDeadLettered,
		})
	}

	detector := NewDeadLetterSurgeDetector(store, 10)
	snapshot := &Snapshot{
		Queues: []domain.Queue{{ID: "q-1", WorkspaceID: "ws-1"}},
	}

	incidents, err := detector.Detect(ctx, snapshot)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(incidents) != 1 {
		t.Fatalf("expected 1 incident, got %d", len(incidents))
	}
	if incidents[0].Severity != domain.IncidentSeveritySEV3 {
		t.Fatalf("expected SEV3, got %s", incidents[0].Severity)
	}
}

func TestDeadLetterSurgeDetector_DefaultThreshold(t *testing.T) {
	t.Parallel()
	detector := NewDeadLetterSurgeDetector(nil, 0)
	if detector.threshold != 25 {
		t.Fatalf("expected default threshold 25, got %d", detector.threshold)
	}

	detector2 := NewDeadLetterSurgeDetector(nil, -5)
	if detector2.threshold != 25 {
		t.Fatalf("expected default threshold 25 for negative input, got %d", detector2.threshold)
	}
}

func TestDeadLetterSurgeDetector_Name(t *testing.T) {
	t.Parallel()
	detector := NewDeadLetterSurgeDetector(nil, 10)
	if detector.Name() != string(domain.IncidentTypeDeadLetterSurge) {
		t.Fatalf("expected %s, got %s", domain.IncidentTypeDeadLetterSurge, detector.Name())
	}
}

func TestDeadLetterSurgeDetector_EmptySnapshot(t *testing.T) {
	t.Parallel()
	detector := NewDeadLetterSurgeDetector(nil, 10)
	snapshot := &Snapshot{Queues: []domain.Queue{}}
	incidents, err := detector.Detect(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(incidents) != 0 {
		t.Fatalf("expected 0 incidents, got %d", len(incidents))
	}
}
