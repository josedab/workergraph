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

func TestChangeCorrelator_CorrelateIncident(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)

	setup := func(t *testing.T, incident domain.Incident, deployments []domain.Deployment) *ChangeCorrelator {
		t.Helper()
		s := memory.NewStore()
		s.UpsertIncident(ctx, incident)
		for _, d := range deployments {
			s.UpsertDeployment(ctx, d)
		}
		return NewChangeCorrelator(s, s, s)
	}

	t.Run("deploy within window returns correlation", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now, QueueIDs: []string{"payments"}}
		deploy := domain.Deployment{ID: "d-1", Service: "payments", SHA: "abc12345", DeployedAt: now.Add(-10 * time.Minute), Environment: "production"}
		cc := setup(t, inc, []domain.Deployment{deploy})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) != 1 {
			t.Fatalf("got %d correlations, want 1", len(corrs))
		}
		if corrs[0].DeploymentID != "d-1" {
			t.Errorf("deployment_id = %s, want d-1", corrs[0].DeploymentID)
		}
		if corrs[0].Score < 0.1 {
			t.Errorf("score too low: %.4f", corrs[0].Score)
		}
	})

	t.Run("deploy outside window returns no correlation", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now}
		deploy := domain.Deployment{ID: "d-1", Service: "other", SHA: "abc12345", DeployedAt: now.Add(-2 * time.Hour)}
		cc := setup(t, inc, []domain.Deployment{deploy})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) != 0 {
			t.Fatalf("got %d correlations, want 0", len(corrs))
		}
	})

	t.Run("deploy after incident within after-window", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now, QueueIDs: []string{"svc"}}
		deploy := domain.Deployment{ID: "d-1", Service: "svc", SHA: "abc12345", DeployedAt: now.Add(3 * time.Minute), Environment: "production"}
		cc := setup(t, inc, []domain.Deployment{deploy})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) != 1 {
			t.Fatalf("got %d correlations, want 1", len(corrs))
		}
	})

	t.Run("temporal proximity affects score", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now, QueueIDs: []string{"svc"}}
		close := domain.Deployment{ID: "d-close", Service: "svc", SHA: "aaa", DeployedAt: now.Add(-1 * time.Minute), Environment: "production"}
		far := domain.Deployment{ID: "d-far", Service: "svc", SHA: "bbb", DeployedAt: now.Add(-25 * time.Minute), Environment: "production"}
		cc := setup(t, inc, []domain.Deployment{close, far})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) < 2 {
			t.Fatalf("got %d correlations, want 2", len(corrs))
		}
		// Sorted by score desc — closer deploy should be first
		if corrs[0].DeploymentID != "d-close" {
			t.Errorf("expected d-close first, got %s", corrs[0].DeploymentID)
		}
		if corrs[0].Score <= corrs[1].Score {
			t.Errorf("close score %.4f should be > far score %.4f", corrs[0].Score, corrs[1].Score)
		}
	})

	t.Run("service overlap increases score", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now, QueueIDs: []string{"payments"}}
		matching := domain.Deployment{ID: "d-match", Service: "payments", SHA: "aaa", DeployedAt: now.Add(-5 * time.Minute)}
		nonMatching := domain.Deployment{ID: "d-no", Service: "billing", SHA: "bbb", DeployedAt: now.Add(-5 * time.Minute)}
		cc := setup(t, inc, []domain.Deployment{matching, nonMatching})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// matching service should score higher
		var matchScore, noMatchScore float64
		for _, c := range corrs {
			if c.DeploymentID == "d-match" {
				matchScore = c.Score
			} else {
				noMatchScore = c.Score
			}
		}
		if matchScore <= noMatchScore {
			t.Errorf("matching service score %.4f should be > non-matching %.4f", matchScore, noMatchScore)
		}
	})

	t.Run("high score gets high confidence reason", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now, QueueIDs: []string{"svc"}}
		deploy := domain.Deployment{ID: "d-1", Service: "svc", SHA: "abc12345678", DeployedAt: now.Add(-1 * time.Minute), Environment: "production"}
		cc := setup(t, inc, []domain.Deployment{deploy})

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) != 1 {
			t.Fatalf("got %d correlations", len(corrs))
		}
		if corrs[0].Reason == "" {
			t.Error("expected non-empty reason")
		}
	})

	t.Run("unknown incident ID returns error", func(t *testing.T) {
		s := memory.NewStore()
		cc := NewChangeCorrelator(s, s, s)
		_, err := cc.CorrelateIncident(ctx, "nonexistent")
		if err == nil {
			t.Fatal("expected error for unknown incident")
		}
	})

	t.Run("no deployments returns empty", func(t *testing.T) {
		inc := domain.Incident{ID: "inc-1", WorkspaceID: "ws", IncType: domain.IncidentTypeRetryStorm, FirstSeenAt: now}
		cc := setup(t, inc, nil)

		corrs, err := cc.CorrelateIncident(ctx, "inc-1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(corrs) != 0 {
			t.Fatalf("got %d correlations, want 0", len(corrs))
		}
	})
}

func TestMinLen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		a, b, want int
	}{
		{5, 8, 5},
		{8, 5, 5},
		{3, 3, 3},
	}
	for _, tt := range tests {
		if got := minLen(tt.a, tt.b); got != tt.want {
			t.Errorf("minLen(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}
