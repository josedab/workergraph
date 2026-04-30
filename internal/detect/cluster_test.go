// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestFingerprint(t *testing.T) {
	t.Parallel()
	t.Run("deterministic", func(t *testing.T) {
		inc := domain.Incident{
			IncType:  domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV2,
			QueueIDs: []string{"q1", "q2"},
		}
		f1 := Fingerprint(inc)
		f2 := Fingerprint(inc)
		if f1 != f2 {
			t.Error("fingerprint should be deterministic")
		}
	})

	t.Run("sorted queueIDs", func(t *testing.T) {
		inc1 := domain.Incident{IncType: domain.IncidentTypeBacklogGrowth, Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q2", "q1"}}
		inc2 := domain.Incident{IncType: domain.IncidentTypeBacklogGrowth, Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q1", "q2"}}
		if Fingerprint(inc1) != Fingerprint(inc2) {
			t.Error("fingerprint should be the same regardless of queue order")
		}
	})
}

func TestNewClusterEngine(t *testing.T) {
	t.Parallel()
	t.Run("zero window defaults to 15min", func(t *testing.T) {
		ce := NewClusterEngine(nil, 0)
		if ce.window != 15*time.Minute {
			t.Errorf("window = %v, want 15m", ce.window)
		}
	})

	t.Run("custom window", func(t *testing.T) {
		ce := NewClusterEngine(nil, 30*time.Minute)
		if ce.window != 30*time.Minute {
			t.Errorf("window = %v, want 30m", ce.window)
		}
	})
}

func TestAssignFingerprint(t *testing.T) {
	t.Parallel()
	ce := NewClusterEngine(nil, 15*time.Minute)
	inc := domain.Incident{
		IncType:  domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV3,
		QueueIDs: []string{"q1"},
	}
	ce.AssignFingerprint(&inc)
	if inc.Fingerprint == "" {
		t.Error("expected fingerprint to be set")
	}
}

func TestGroupIncident(t *testing.T) {
	t.Parallel()
	now := time.Now()

	t.Run("new fingerprint creates cluster", func(t *testing.T) {
		ce := NewClusterEngine(nil, 15*time.Minute)
		inc := &domain.Incident{
			ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now,
		}
		clusterID := ce.GroupIncident(inc)
		if clusterID == "" {
			t.Fatal("expected cluster ID")
		}
		if inc.ClusterID != clusterID {
			t.Error("incident's ClusterID should be set")
		}

		clusters := ce.ListClusters()
		if len(clusters) != 1 {
			t.Fatalf("clusters = %d, want 1", len(clusters))
		}
		if clusters[0].Count != 1 {
			t.Errorf("count = %d, want 1", clusters[0].Count)
		}
	})

	t.Run("same fingerprint within window joins cluster", func(t *testing.T) {
		ce := NewClusterEngine(nil, 15*time.Minute)
		inc1 := &domain.Incident{
			ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now,
		}
		inc2 := &domain.Incident{
			ID: "i2", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now.Add(5 * time.Minute),
		}
		id1 := ce.GroupIncident(inc1)
		id2 := ce.GroupIncident(inc2)
		if id1 != id2 {
			t.Error("should join same cluster within window")
		}
		c, _ := ce.GetCluster(id1)
		if c.Count != 2 {
			t.Errorf("count = %d, want 2", c.Count)
		}
	})

	t.Run("same fingerprint outside window creates new cluster", func(t *testing.T) {
		ce := NewClusterEngine(nil, 15*time.Minute)
		inc1 := &domain.Incident{
			ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now,
		}
		inc2 := &domain.Incident{
			ID: "i2", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now.Add(20 * time.Minute),
		}
		id1 := ce.GroupIncident(inc1)
		id2 := ce.GroupIncident(inc2)
		if id1 == id2 {
			t.Error("should create new cluster outside window")
		}
	})

	t.Run("severity escalation", func(t *testing.T) {
		ce := NewClusterEngine(nil, 15*time.Minute)
		// Set same fingerprint manually so they cluster together
		fp := "shared-fingerprint"
		inc1 := &domain.Incident{
			ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now, Fingerprint: fp,
		}
		inc2 := &domain.Incident{
			ID: "i2", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV1, QueueIDs: []string{"q1"},
			FirstSeenAt: now.Add(time.Minute), Fingerprint: fp,
		}
		id := ce.GroupIncident(inc1)
		ce.GroupIncident(inc2)
		c, _ := ce.GetCluster(id)
		if c.Severity != domain.IncidentSeveritySEV1 {
			t.Errorf("severity = %q, want sev1", c.Severity)
		}
	})

	t.Run("LastSeenAt and Count updates", func(t *testing.T) {
		ce := NewClusterEngine(nil, 15*time.Minute)
		inc1 := &domain.Incident{
			ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: now,
		}
		later := now.Add(5 * time.Minute)
		inc2 := &domain.Incident{
			ID: "i2", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
			FirstSeenAt: later,
		}
		id := ce.GroupIncident(inc1)
		ce.GroupIncident(inc2)
		c, _ := ce.GetCluster(id)
		if !c.LastSeenAt.Equal(later) {
			t.Errorf("LastSeenAt = %v, want %v", c.LastSeenAt, later)
		}
		if c.Count != 2 {
			t.Errorf("count = %d, want 2", c.Count)
		}
	})
}

func TestListClustersSorted(t *testing.T) {
	t.Parallel()
	now := time.Now()
	ce := NewClusterEngine(nil, 15*time.Minute)
	ce.GroupIncident(&domain.Incident{
		ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
		FirstSeenAt: now.Add(-time.Hour),
	})
	ce.GroupIncident(&domain.Incident{
		ID: "i2", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q2"},
		FirstSeenAt: now,
	})

	clusters := ce.ListClusters()
	if len(clusters) != 2 {
		t.Fatalf("clusters = %d, want 2", len(clusters))
	}
	if clusters[0].LastSeenAt.Before(clusters[1].LastSeenAt) {
		t.Error("expected sorted by LastSeenAt descending")
	}
}

func TestGetCluster(t *testing.T) {
	t.Parallel()
	ce := NewClusterEngine(nil, 15*time.Minute)
	inc := &domain.Incident{
		ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
		FirstSeenAt: time.Now(),
	}
	id := ce.GroupIncident(inc)

	t.Run("existing", func(t *testing.T) {
		c, ok := ce.GetCluster(id)
		if !ok {
			t.Fatal("expected to find cluster")
		}
		if c.ID != id {
			t.Errorf("id = %q, want %q", c.ID, id)
		}
	})

	t.Run("unknown", func(t *testing.T) {
		_, ok := ce.GetCluster("nonexistent")
		if ok {
			t.Error("should not find unknown cluster")
		}
	})
}

func TestSuppression(t *testing.T) {
	t.Parallel()
	ce := NewClusterEngine(nil, 15*time.Minute)

	t.Run("no rule", func(t *testing.T) {
		if ce.IsSuppressed("fp-1") {
			t.Error("should not be suppressed without rule")
		}
	})

	t.Run("active rule", func(t *testing.T) {
		ce.AddSuppression(domain.SuppressionRule{
			Fingerprint: "fp-1",
			ExpiresAt:   time.Now().Add(time.Hour),
		})
		if !ce.IsSuppressed("fp-1") {
			t.Error("should be suppressed with active rule")
		}
	})

	t.Run("expired rule", func(t *testing.T) {
		ce.AddSuppression(domain.SuppressionRule{
			Fingerprint: "fp-2",
			ExpiresAt:   time.Now().Add(-time.Hour),
		})
		if ce.IsSuppressed("fp-2") {
			t.Error("should not be suppressed with expired rule")
		}
	})
}

func TestRebuildClusters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := memory.NewStore()

	now := time.Now()
	s.UpsertIncident(ctx, domain.Incident{
		ID: "i1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, QueueIDs: []string{"q1"},
		Status: domain.IncidentStatusActive, FirstSeenAt: now,
	})
	s.UpsertIncident(ctx, domain.Incident{
		ID: "i2", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q2"},
		Status: domain.IncidentStatusResolved, FirstSeenAt: now,
	})

	ce := NewClusterEngine(s, 15*time.Minute)
	if err := ce.RebuildClusters(ctx); err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	clusters := ce.ListClusters()
	// Only i1 should be clustered (i2 is resolved)
	if len(clusters) != 1 {
		t.Errorf("clusters = %d, want 1", len(clusters))
	}
}

func TestSeverityRank(t *testing.T) {
	t.Parallel()
	tests := []struct {
		sev  domain.IncidentSeverity
		want int
	}{
		{domain.IncidentSeveritySEV1, 1},
		{domain.IncidentSeveritySEV2, 2},
		{domain.IncidentSeveritySEV3, 3},
		{domain.IncidentSeveritySEV4, 4},
		{domain.IncidentSeveritySEV5, 5},
		{"unknown", 6},
	}
	for _, tt := range tests {
		if got := severityRank(tt.sev); got != tt.want {
			t.Errorf("severityRank(%q) = %d, want %d", tt.sev, got, tt.want)
		}
	}
}

func TestClusterEngineConcurrent(t *testing.T) {
	t.Parallel()
	ce := NewClusterEngine(nil, 15*time.Minute)
	now := time.Now()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			inc := &domain.Incident{
				ID: "i-" + time.Now().String(),
				IncType: domain.IncidentTypeBacklogGrowth,
				Severity: domain.IncidentSeveritySEV3,
				QueueIDs: []string{"q1"},
				FirstSeenAt: now.Add(time.Duration(n) * time.Second),
			}
			ce.GroupIncident(inc)
			ce.ListClusters()
			ce.IsSuppressed("fp")
		}(i)
	}
	wg.Wait()
}
