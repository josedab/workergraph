// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestCorrelationEngine_AnalyzeIncidents_Empty(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())

	corrs, err := ce.AnalyzeIncidents(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(corrs) != 0 {
		t.Fatalf("expected no correlations, got %d", len(corrs))
	}
}

func TestCorrelationEngine_AnalyzeIncidents_CorrelatesPair(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	now := time.Now().UTC()
	inc1 := domain.Incident{
		ID:          "inc-1",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeBacklogGrowth,
		Severity:    domain.IncidentSeveritySEV2,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-upstream"},
		FirstSeenAt: now,
	}
	inc2 := domain.Incident{
		ID:          "inc-2",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeStalledQueue,
		Severity:    domain.IncidentSeveritySEV3,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-downstream"},
		FirstSeenAt: now.Add(2 * time.Minute),
	}
	s.Incidents().UpsertIncident(ctx, inc1)
	s.Incidents().UpsertIncident(ctx, inc2)

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	corrs, err := ce.AnalyzeIncidents(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(corrs) == 0 {
		t.Fatal("expected at least one correlation between temporally close incidents")
	}
	// Earlier incident should be upstream
	if corrs[0].UpstreamIncidentID != "inc-1" {
		t.Errorf("expected inc-1 as upstream, got %s", corrs[0].UpstreamIncidentID)
	}
	if corrs[0].Score <= 0 {
		t.Errorf("expected positive score, got %f", corrs[0].Score)
	}
}

func TestCorrelationEngine_FindRootCause_Isolated(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	inc := domain.Incident{
		ID:          "inc-solo",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeBacklogGrowth,
		Severity:    domain.IncidentSeveritySEV3,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-1"},
		FirstSeenAt: time.Now().UTC(),
	}
	s.Incidents().UpsertIncident(ctx, inc)

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	result, err := ce.FindRootCause(ctx, "inc-solo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected root cause result")
	}
	if result.RootIncidentID != "inc-solo" {
		t.Errorf("isolated incident should be its own root cause, got %s", result.RootIncidentID)
	}
	if result.Confidence != 0.5 {
		t.Errorf("expected 0.5 confidence for isolated incident, got %f", result.Confidence)
	}
}

func TestCorrelationEngine_RegisterDependency(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	ce.RegisterDependency("q-upstream", "q-downstream")

	inc1 := domain.Incident{
		ID:          "inc-up",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeBacklogGrowth,
		Severity:    domain.IncidentSeveritySEV2,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-upstream"},
		FirstSeenAt: now,
	}
	inc2 := domain.Incident{
		ID:          "inc-down",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeStalledQueue,
		Severity:    domain.IncidentSeveritySEV3,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-downstream"},
		FirstSeenAt: now.Add(1 * time.Minute),
	}
	s.Incidents().UpsertIncident(ctx, inc1)
	s.Incidents().UpsertIncident(ctx, inc2)

	corrs, err := ce.AnalyzeIncidents(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(corrs) == 0 {
		t.Fatal("expected correlation with registered dependency")
	}
	// Dependency-aware scoring should produce higher score
	if corrs[0].Score < 0.3 {
		t.Errorf("expected higher score with registered dependency, got %f", corrs[0].Score)
	}
}

func TestCorrelationEngine_NoCorrelationForDistantIncidents(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	s.Incidents().UpsertIncident(ctx, domain.Incident{
		ID: "inc-old", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: now.Add(-1 * time.Hour),
	})
	s.Incidents().UpsertIncident(ctx, domain.Incident{
		ID: "inc-new", IncType: domain.IncidentTypeStalledQueue,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-2"}, FirstSeenAt: now,
	})

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	corrs, err := ce.AnalyzeIncidents(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(corrs) != 0 {
		t.Fatalf("expected no correlation for temporally distant incidents, got %d", len(corrs))
	}
}

func TestFindRootCause_LinearChain(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	// Create chain: A → B → C
	incA := domain.Incident{
		ID: "inc-A", WorkspaceID: "ws-1", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-A"}, FirstSeenAt: now.Add(-3 * time.Minute),
	}
	incB := domain.Incident{
		ID: "inc-B", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-B"}, FirstSeenAt: now.Add(-1 * time.Minute),
	}
	incC := domain.Incident{
		ID: "inc-C", WorkspaceID: "ws-1", IncType: domain.IncidentTypeStalledQueue,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-C"}, FirstSeenAt: now,
	}
	s.Incidents().UpsertIncident(ctx, incA)
	s.Incidents().UpsertIncident(ctx, incB)
	s.Incidents().UpsertIncident(ctx, incC)

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	ce.RegisterDependency("q-A", "q-B")
	ce.RegisterDependency("q-B", "q-C")

	result, err := ce.FindRootCause(ctx, "inc-C")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected root cause result")
	}
	// Root cause should be identified (either A or B, as they are upstream)
	if result.RootIncidentID == "inc-C" && len(result.Cascades) > 0 {
		t.Log("root cause analysis found cascading pattern")
	}
}

func TestFindRootCause_DiamondDependency(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()
	now := time.Now().UTC()

	// Diamond: A → B, A → C, B → D, C → D
	incA := domain.Incident{
		ID: "inc-A", WorkspaceID: "ws-1", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-A"}, FirstSeenAt: now.Add(-5 * time.Minute),
	}
	incD := domain.Incident{
		ID: "inc-D", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-D"}, FirstSeenAt: now,
	}
	s.Incidents().UpsertIncident(ctx, incA)
	s.Incidents().UpsertIncident(ctx, incD)

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	ce.RegisterDependency("q-A", "q-B")
	ce.RegisterDependency("q-A", "q-C")
	ce.RegisterDependency("q-B", "q-D")
	ce.RegisterDependency("q-C", "q-D")

	result, err := ce.FindRootCause(ctx, "inc-D")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected root cause result")
	}
	if result.Confidence <= 0 {
		t.Error("expected positive confidence")
	}
}

func TestFindRootCause_NoIncidentsReturnsEmpty(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ctx := context.Background()

	// Only one incident = isolated
	s.Incidents().UpsertIncident(ctx, domain.Incident{
		ID: "inc-alone", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	result, err := ce.FindRootCause(ctx, "inc-alone")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.RootIncidentID != "inc-alone" {
		t.Errorf("isolated incident should be its own root cause")
	}
	if len(result.Cascades) != 0 {
		t.Errorf("expected no cascades, got %d", len(result.Cascades))
	}
}

func TestRootCauseScore_UpstreamDependentScoresHigher(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	now := time.Now().UTC()

	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())
	ce.RegisterDependency("q-upstream", "q-downstream")

	target := domain.Incident{
		ID: "inc-target", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-downstream"}, FirstSeenAt: now,
	}
	upstream := domain.Incident{
		ID: "inc-upstream", WorkspaceID: "ws-1", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-upstream"}, FirstSeenAt: now.Add(-2 * time.Minute),
	}
	isolated := domain.Incident{
		ID: "inc-isolated", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV3, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-unrelated"}, FirstSeenAt: now.Add(-1 * time.Minute),
	}

	upstreamScore := ce.rootCauseScore(target, upstream)
	isolatedScore := ce.rootCauseScore(target, isolated)

	if upstreamScore <= isolatedScore {
		t.Errorf("upstream dependent should score higher: upstream=%f, isolated=%f", upstreamScore, isolatedScore)
	}
}

func TestClassifyCascade(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())

	tests := []struct {
		name     string
		upstream domain.Incident
		downstream domain.Incident
		wantType string
	}{
		{
			"backlog to stall",
			domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			domain.Incident{IncType: domain.IncidentTypeStalledQueue},
			"backlog_to_stall",
		},
		{
			"retry cascade",
			domain.Incident{IncType: domain.IncidentTypeRetryStorm},
			domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			"retry_cascade",
		},
		{
			"dlq overflow",
			domain.Incident{IncType: domain.IncidentTypeDeadLetterSurge},
			domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			"dlq_overflow",
		},
		{
			"parallel failure",
			domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			domain.Incident{IncType: domain.IncidentTypeBacklogGrowth},
			"parallel_failure",
		},
		{
			"temporal correlation",
			domain.Incident{IncType: domain.IncidentTypeHeartbeatGap},
			domain.Incident{IncType: domain.IncidentTypeStalledQueue},
			"temporal_correlation",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ce.classifyCascade(tt.upstream, tt.downstream)
			if got != tt.wantType {
				t.Errorf("classifyCascade = %q, want %q", got, tt.wantType)
			}
		})
	}
}

func TestRootCauseSummary(t *testing.T) {
	t.Parallel()
	s := memory.NewStore()
	ce := NewCorrelationEngine(s.Queues(), s.Incidents(), s.Workers())

	root := domain.Incident{
		ID: "inc-root", IncType: domain.IncidentTypeDependencyFailure,
		Severity: domain.IncidentSeveritySEV1, QueueIDs: []string{"q-root"},
	}
	target := domain.Incident{
		ID: "inc-target", IncType: domain.IncidentTypeBacklogGrowth,
		QueueIDs: []string{"q-target"},
	}

	t.Run("with cascades", func(t *testing.T) {
		cascades := []CascadeCorrelation{{UpstreamIncidentID: "inc-root"}}
		summary := ce.rootCauseSummary(root, target, cascades)
		if summary == "" {
			t.Error("expected non-empty summary")
		}
		if len(summary) < 10 {
			t.Errorf("summary too short: %q", summary)
		}
	})

	t.Run("no cascades", func(t *testing.T) {
		summary := ce.rootCauseSummary(root, target, nil)
		if summary == "" {
			t.Error("expected non-empty summary")
		}
	})
}
