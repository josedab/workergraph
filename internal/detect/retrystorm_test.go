// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestRetryStormDetector(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	tests := []struct {
		name           string
		threshold      float64
		queues         []domain.Queue
		wantCount      int
		wantSeverity   domain.IncidentSeverity
		checkConfLower float64
		checkConfUpper float64
	}{
		{
			name:      "default threshold when zero",
			threshold: 0,
			queues:    []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.35}},
			wantCount: 1,
		},
		{
			name:      "no incident below threshold",
			threshold: 0.3,
			queues:    []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.2}},
			wantCount: 0,
		},
		{
			name:         "SEV4 for rate just above threshold",
			threshold:    0.3,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.35}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV4,
		},
		{
			name:         "SEV3 for rate >= 0.4",
			threshold:    0.3,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.45}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV3,
		},
		{
			name:         "SEV2 for rate >= 0.5",
			threshold:    0.3,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.55}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV2,
		},
		{
			name:         "SEV1 for rate >= 0.75",
			threshold:    0.3,
			queues:       []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.80}},
			wantCount:    1,
			wantSeverity: domain.IncidentSeveritySEV1,
		},
		{
			name:           "confidence ~0.80 for 30% retry rate",
			threshold:      0.3,
			queues:         []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.30}},
			wantCount:      1,
			checkConfLower: 0.79,
			checkConfUpper: 0.81,
		},
		{
			name:           "confidence caps at 0.99",
			threshold:      0.3,
			queues:         []domain.Queue{{ID: "q1", WorkspaceID: "ws", RetryRate: 0.90}},
			wantCount:      1,
			checkConfLower: 0.98,
			checkConfUpper: 1.0,
		},
		{
			name:      "multiple queues produce multiple incidents",
			threshold: 0.3,
			queues: []domain.Queue{
				{ID: "q1", WorkspaceID: "ws", RetryRate: 0.4},
				{ID: "q2", WorkspaceID: "ws", RetryRate: 0.6},
			},
			wantCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := NewRetryStormDetector(tt.threshold)
			if d.Name() != string(domain.IncidentTypeRetryStorm) {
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
			if tt.checkConfLower > 0 && tt.wantCount > 0 {
				conf := incidents[0].Findings[0].Confidence
				if conf < tt.checkConfLower || conf > tt.checkConfUpper {
					t.Errorf("confidence = %.4f, want [%.2f, %.2f]", conf, tt.checkConfLower, tt.checkConfUpper)
				}
			}
		})
	}
}
