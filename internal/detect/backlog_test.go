// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"strings"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestBacklogGrowthDetector(t *testing.T) {
	t.Parallel()
	threshold := 1000
	d := NewBacklogGrowthDetector(threshold)

	if d.Name() != "backlog_growth" {
		t.Fatalf("expected name 'backlog_growth', got %q", d.Name())
	}

	tests := []struct {
		name         string
		backlog      int
		riskScore    float64
		wantIncident bool
		wantSeverity domain.IncidentSeverity
	}{
		{name: "ratio>=10 SEV1", backlog: 10000, riskScore: 75, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV1},
		{name: "risk>=95 SEV1", backlog: 1500, riskScore: 95, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV1},
		{name: "ratio>=5 SEV2", backlog: 5000, riskScore: 75, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV2},
		{name: "risk>=90 SEV2", backlog: 1500, riskScore: 90, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV2},
		{name: "ratio>=2 SEV3", backlog: 2000, riskScore: 75, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV3},
		{name: "risk>=80 SEV3", backlog: 1500, riskScore: 80, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV3},
		{name: "ratio<2 SEV4", backlog: 1100, riskScore: 75, wantIncident: true, wantSeverity: domain.IncidentSeveritySEV4},
		{name: "backlog below threshold", backlog: 500, riskScore: 90, wantIncident: false},
		{name: "risk score <=70", backlog: 5000, riskScore: 70, wantIncident: false},
		{name: "both below", backlog: 500, riskScore: 50, wantIncident: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot := &Snapshot{
				Queues: []domain.Queue{{
					ID: "q-1", WorkspaceID: "ws-1", Name: "test-queue",
					BacklogDepth: tt.backlog, RiskScore: tt.riskScore,
				}},
			}
			incidents, err := d.Detect(context.Background(), snapshot)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantIncident {
				if len(incidents) != 1 {
					t.Fatalf("expected 1 incident, got %d", len(incidents))
				}
				if incidents[0].Severity != tt.wantSeverity {
					t.Fatalf("expected severity %q, got %q", tt.wantSeverity, incidents[0].Severity)
				}
				if incidents[0].Findings[0].Confidence > 0.99 {
					t.Fatalf("confidence should be capped at 0.99, got %f", incidents[0].Findings[0].Confidence)
				}
				if incidents[0].Findings[0].Confidence < 0.70 {
					t.Fatalf("confidence should be at least 0.70, got %f", incidents[0].Findings[0].Confidence)
				}
				// Check evidence refs format
				refs := incidents[0].Findings[0].EvidenceRefs
				if len(refs) != 3 {
					t.Fatalf("expected 3 evidence refs, got %d", len(refs))
				}
				if !strings.HasPrefix(refs[0], "queue:") || !strings.HasPrefix(refs[1], "metric:backlog_depth:") || !strings.HasPrefix(refs[2], "metric:risk_score:") {
					t.Fatalf("unexpected evidence refs: %v", refs)
				}
			} else {
				if len(incidents) != 0 {
					t.Fatalf("expected 0 incidents, got %d", len(incidents))
				}
			}
		})
	}
}

func TestBacklogGrowthDetectorDefaultThreshold(t *testing.T) {
	t.Parallel()
	d := NewBacklogGrowthDetector(0)
	if d.threshold != 10000 {
		t.Fatalf("expected default threshold 10000, got %d", d.threshold)
	}

	d2 := NewBacklogGrowthDetector(-1)
	if d2.threshold != 10000 {
		t.Fatalf("expected default threshold 10000 for negative, got %d", d2.threshold)
	}
}
