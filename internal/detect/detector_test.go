// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// stubDetector is a test double implementing the Detector interface.
type stubDetector struct {
	name      string
	incidents []domain.Incident
	err       error
}

func (d *stubDetector) Name() string { return d.name }
func (d *stubDetector) Detect(_ context.Context, _ *Snapshot) ([]domain.Incident, error) {
	return d.incidents, d.err
}

func TestNewEngine(t *testing.T) {
	t.Parallel()
	t.Run("zero interval defaults to 1 minute", func(t *testing.T) {
		e := NewEngine(nil, nil, nil, 0)
		if e.interval != time.Minute {
			t.Errorf("interval = %v, want 1m", e.interval)
		}
	})

	t.Run("negative interval defaults to 1 minute", func(t *testing.T) {
		e := NewEngine(nil, nil, nil, -5*time.Second)
		if e.interval != time.Minute {
			t.Errorf("interval = %v, want 1m", e.interval)
		}
	})

	t.Run("valid interval", func(t *testing.T) {
		e := NewEngine(nil, nil, nil, 30*time.Second)
		if e.interval != 30*time.Second {
			t.Errorf("interval = %v, want 30s", e.interval)
		}
	})
}

func TestRegister(t *testing.T) {
	t.Parallel()
	e := NewEngine(nil, nil, nil, time.Minute)

	t.Run("nil detector ignored", func(t *testing.T) {
		e.Register(nil)
		if len(e.detectors) != 0 {
			t.Errorf("detectors = %d, want 0", len(e.detectors))
		}
	})

	t.Run("valid detector added", func(t *testing.T) {
		e.Register(&stubDetector{name: "test"})
		if len(e.detectors) != 1 {
			t.Errorf("detectors = %d, want 1", len(e.detectors))
		}
	})
}

func TestRunOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("nil queue store", func(t *testing.T) {
		e := NewEngine(nil, nil, nil, time.Minute)
		_, err := e.RunOnce(ctx)
		if err == nil || err.Error() != "detect: queue store is nil" {
			t.Fatalf("expected nil queue error, got %v", err)
		}
	})

	t.Run("nil worker store", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, nil, nil, time.Minute)
		_, err := e.RunOnce(ctx)
		if err == nil || err.Error() != "detect: worker store is nil" {
			t.Fatalf("expected nil worker error, got %v", err)
		}
	})

	t.Run("detector error propagated", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, s, s, time.Minute)
		e.Register(&stubDetector{name: "bad", err: errors.New("boom")})
		_, err := e.RunOnce(ctx)
		if err == nil {
			t.Fatal("expected error from detector")
		}
	})

	t.Run("multiple detectors", func(t *testing.T) {
		s := memory.NewStore()
		s.UpsertQueue(ctx, domain.Queue{ID: "q1"})
		e := NewEngine(s, s, s, time.Minute)
		e.Register(&stubDetector{name: "d1", incidents: []domain.Incident{{ID: "i1", IncType: domain.IncidentTypeBacklogGrowth}}})
		e.Register(&stubDetector{name: "d2", incidents: []domain.Incident{{ID: "i2", IncType: domain.IncidentTypeRetryStorm}}})

		incidents, err := e.RunOnce(ctx)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(incidents) != 2 {
			t.Errorf("incidents = %d, want 2", len(incidents))
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		s := memory.NewStore()
		s.UpsertQueue(ctx, domain.Queue{ID: "q1"})
		e := NewEngine(s, s, s, time.Minute)
		e.Register(&stubDetector{name: "slow", incidents: []domain.Incident{{ID: "i1"}}})

		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := e.RunOnce(canceledCtx)
		if err == nil {
			t.Fatal("expected context cancelled error")
		}
	})
}

func TestPersistNewIncidents(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("new incident persisted", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, s, s, time.Minute)

		incidents := []domain.Incident{{
			ID:          "i1",
			WorkspaceID: "ws",
			IncType:     domain.IncidentTypeBacklogGrowth,
			Status:      domain.IncidentStatusActive,
			QueueIDs:    []string{"q1"},
			FirstSeenAt: time.Now(),
			Findings:    []domain.Finding{{Summary: "test"}},
		}}
		if err := e.persistNewIncidents(ctx, incidents); err != nil {
			t.Fatalf("persist: %v", err)
		}

		stored, _ := s.ListIncidents(ctx, domain.IncidentFilters{})
		if len(stored) != 1 {
			t.Errorf("stored = %d, want 1", len(stored))
		}
	})

	t.Run("duplicate skipped", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, s, s, time.Minute)
		now := time.Now()
		inc := domain.Incident{
			ID:          "i1",
			WorkspaceID: "ws",
			IncType:     domain.IncidentTypeBacklogGrowth,
			Status:      domain.IncidentStatusActive,
			QueueIDs:    []string{"q1"},
			FirstSeenAt: now,
			Findings:    []domain.Finding{{Summary: "test"}},
		}
		e.persistNewIncidents(ctx, []domain.Incident{inc})
		e.persistNewIncidents(ctx, []domain.Incident{inc})

		stored, _ := s.ListIncidents(ctx, domain.IncidentFilters{})
		if len(stored) != 1 {
			t.Errorf("stored = %d, want 1 (duplicate should be skipped)", len(stored))
		}
	})

	t.Run("empty status defaults", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, s, s, time.Minute)

		inc := domain.Incident{IncType: domain.IncidentTypeRetryStorm, Findings: []domain.Finding{{Summary: "x"}}}
		e.persistNewIncidents(ctx, []domain.Incident{inc})

		stored, _ := s.ListIncidents(ctx, domain.IncidentFilters{})
		if len(stored) != 1 {
			t.Fatalf("stored = %d, want 1", len(stored))
		}
		if stored[0].Status != domain.IncidentStatusActive {
			t.Errorf("status = %q, want active", stored[0].Status)
		}
		if stored[0].ID == "" {
			t.Error("expected auto-generated ID")
		}
	})

	t.Run("resolved incidents are re-creatable", func(t *testing.T) {
		s := memory.NewStore()
		e := NewEngine(s, s, s, time.Minute)
		now := time.Now()
		inc := domain.Incident{
			ID: "old-inc", WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth,
			Status: domain.IncidentStatusResolved, QueueIDs: []string{"q1"},
			FirstSeenAt: now, Findings: []domain.Finding{{Summary: "test"}},
		}
		s.UpsertIncident(ctx, inc)

		// New incident with same key but different ID
		newInc := domain.Incident{
			ID: "new-inc", WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth,
			Status: domain.IncidentStatusActive, QueueIDs: []string{"q1"},
			FirstSeenAt: now, Findings: []domain.Finding{{Summary: "test"}},
		}
		e.persistNewIncidents(ctx, []domain.Incident{newInc})
		stored, _ := s.ListIncidents(ctx, domain.IncidentFilters{})
		if len(stored) != 2 {
			t.Errorf("stored = %d, want 2", len(stored))
		}
	})
}

func TestIncidentKey(t *testing.T) {
	t.Parallel()
	t.Run("deterministic", func(t *testing.T) {
		inc := domain.Incident{
			WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth,
			QueueIDs: []string{"q2", "q1"},
			Findings: []domain.Finding{{Summary: "b"}, {Summary: "a"}},
		}
		k1 := incidentKey(inc)
		k2 := incidentKey(inc)
		if k1 != k2 {
			t.Error("keys should be deterministic")
		}
	})

	t.Run("sorted findings", func(t *testing.T) {
		inc1 := domain.Incident{
			WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth,
			QueueIDs: []string{"q1"}, Findings: []domain.Finding{{Summary: "a"}, {Summary: "b"}},
		}
		inc2 := domain.Incident{
			WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth,
			QueueIDs: []string{"q1"}, Findings: []domain.Finding{{Summary: "b"}, {Summary: "a"}},
		}
		if incidentKey(inc1) != incidentKey(inc2) {
			t.Error("keys should be the same regardless of finding order")
		}
	})

	t.Run("empty findings", func(t *testing.T) {
		inc := domain.Incident{WorkspaceID: "ws", IncType: domain.IncidentTypeBacklogGrowth}
		key := incidentKey(inc)
		if key == "" {
			t.Error("key should not be empty")
		}
	})
}

func TestUniqueStrings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   []string
		want int
	}{
		{"empty", nil, 0},
		{"duplicates", []string{"a", "b", "a", "c"}, 3},
		{"empty strings filtered", []string{"", "a", ""}, 1},
		{"sorted output", []string{"c", "a", "b"}, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := uniqueStrings(tt.in)
			if tt.want == 0 && got != nil {
				t.Errorf("expected nil, got %v", got)
				return
			}
			if len(got) != tt.want {
				t.Errorf("len = %d, want %d", len(got), tt.want)
			}
			// Check sorted
			for i := 1; i < len(got); i++ {
				if got[i] < got[i-1] {
					t.Errorf("not sorted: %v", got)
				}
			}
		})
	}
}

func TestRunContextCancellation(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	e := NewEngine(s, s, s, time.Minute)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := e.Run(ctx)
	if err == nil {
		t.Fatal("expected context error")
	}
}

func TestRunNilIncidentStore(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	e := NewEngine(s, s, nil, time.Minute)
	err := e.Run(context.Background())
	if err == nil || err.Error() != "detect: incident store is nil" {
		t.Fatalf("expected nil incident store error, got %v", err)
	}
}
