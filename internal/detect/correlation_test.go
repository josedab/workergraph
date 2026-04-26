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
