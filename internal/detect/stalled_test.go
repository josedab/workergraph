// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestStalledQueueDetector(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tests := []struct {
		name         string
		backlog      int
		drain        int
		queues       []domain.Queue
		wantCount    int
		wantSeverity domain.IncidentSeverity
	}{
		{
			name:      "defaults when zero thresholds",
			backlog:   0,
			drain:     0,
			queues:    []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 1500, DrainETASeconds: 4000}},
			wantCount: 1,
		},
		{
			name:      "no incident for healthy queue",
			backlog:   100,
			drain:     60,
			queues:    []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 50, DrainETASeconds: 30}},
			wantCount: 0,
		},
		{
			name:         "explicit stalled status triggers SEV2",
			backlog:      100,
			drain:        60,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", Name: "stalled-q", Status: domain.QueueStatusStalled}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV2,
		},
		{
			name:         "slow drain triggers SEV3",
			backlog:      100,
			drain:        60,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 150, DrainETASeconds: 80}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV3,
		},
		{
			name:         "high backlog triggers SEV2",
			backlog:      100,
			drain:        60,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 600, DrainETASeconds: 80}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV2,
		},
		{
			name:         "very high backlog triggers SEV1",
			backlog:      100,
			drain:        60,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 1100, DrainETASeconds: 80}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV1,
		},
		{
			name:         "very high drain ETA triggers SEV1",
			backlog:      100,
			drain:        60,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 150, DrainETASeconds: 250}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV1,
		},
		{
			name:    "backlog high but drain low does not trigger",
			backlog: 100,
			drain:   60,
			queues:  []domain.Queue{{ID: "q1", WorkspaceID: "ws", BacklogDepth: 200, DrainETASeconds: 50}},
			// backlog >= threshold but drain < threshold: slowDrain is false
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := NewStalledQueueDetector(tt.backlog, tt.drain)
			if d.Name() != string(domain.IncidentTypeStalledQueue) {
				t.Fatalf("Name() = %q", d.Name())
			}
			incidents, err := d.Detect(ctx, &Snapshot{Queues: tt.queues})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(incidents) != tt.wantCount {
				t.Fatalf("got %d incidents, want %d", len(incidents), tt.wantCount)
			}
			if tt.wantCount > 0 && tt.wantSeverity != "" {
				if incidents[0].Severity != tt.wantSeverity {
					t.Errorf("severity = %s, want %s", incidents[0].Severity, tt.wantSeverity)
				}
			}
		})
	}
}
