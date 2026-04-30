// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestHeartbeatGapDetector(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	threshold := 5 * time.Minute

	tests := []struct {
		name           string
		threshold      time.Duration
		workers        []domain.Worker
		wantCount      int
		wantSeverity   domain.IncidentSeverity
		checkConfLower float64
		checkConfUpper float64
	}{
		{
			name:      "default threshold when zero",
			threshold: 0,
			workers:   []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-6 * time.Minute)}},
			wantCount: 1,
		},
		{
			name:      "no incident when within threshold",
			threshold: threshold,
			workers:   []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-2 * time.Minute)}},
			wantCount: 0,
		},
		{
			name:         "SEV3 for gap just over threshold",
			threshold:    threshold,
			workers:      []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-6 * time.Minute)}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV3,
		},
		{
			name:         "SEV2 for gap >= 3x threshold",
			threshold:    threshold,
			workers:      []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-16 * time.Minute)}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV2,
		},
		{
			name:         "SEV1 for gap >= 6x threshold",
			threshold:    threshold,
			workers:      []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-31 * time.Minute)}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV1,
		},
		{
			name:           "confidence proportional to gap",
			threshold:      threshold,
			workers:        []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-6 * time.Minute)}},
			wantCount:      1,
			checkConfLower: 0.75,
			checkConfUpper: 0.90,
		},
		{
			name:           "confidence near 0.99 for large gap",
			threshold:      threshold,
			workers:        []domain.Worker{{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-60 * time.Minute)}},
			wantCount:      1,
			checkConfLower: 0.95,
			checkConfUpper: 1.0,
		},
		{
			name:         "zero heartbeat time treated as exceeding threshold",
			threshold:    threshold,
			workers:      []domain.Worker{{ID: "w1", WorkspaceID: "ws"}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV3,
		},
		{
			name:      "multiple workers generate multiple incidents",
			threshold: threshold,
			workers: []domain.Worker{
				{ID: "w1", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-6 * time.Minute)},
				{ID: "w2", WorkspaceID: "ws", LastHeartbeatAt: time.Now().Add(-20 * time.Minute)},
			},
			wantCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := NewHeartbeatGapDetector(tt.threshold)
			if d.Name() != string(domain.IncidentTypeHeartbeatGap) {
				t.Fatalf("Name() = %q", d.Name())
			}
			incidents, err := d.Detect(ctx, &Snapshot{Workers: tt.workers})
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
			if tt.checkConfLower > 0 && tt.wantCount > 0 {
				conf := incidents[0].Findings[0].Confidence
				if conf < tt.checkConfLower || conf > tt.checkConfUpper {
					t.Errorf("confidence = %.4f, want [%.2f, %.2f]", conf, tt.checkConfLower, tt.checkConfUpper)
				}
			}
		})
	}
}
