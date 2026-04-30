// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestDetectors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		detector   Detector
		snapshot   *Snapshot
		wantType   domain.IncidentType
		wantQueues []string
	}{
		{
			name:       "backlog growth",
			detector:   NewBacklogGrowthDetector(100),
			snapshot:   &Snapshot{Queues: []domain.Queue{{ID: "queue-backlog", WorkspaceID: "ws-1", Name: "payments", BacklogDepth: 450, RiskScore: 91}}},
			wantType:   domain.IncidentTypeBacklogGrowth,
			wantQueues: []string{"queue-backlog"},
		},
		{
			name:       "retry storm",
			detector:   NewRetryStormDetector(0.2),
			snapshot:   &Snapshot{Queues: []domain.Queue{{ID: "queue-retry", WorkspaceID: "ws-1", Name: "email", RetryRate: 0.55, BacklogDepth: 80}}},
			wantType:   domain.IncidentTypeRetryStorm,
			wantQueues: []string{"queue-retry"},
		},
		{
			name:       "stalled queue",
			detector:   NewStalledQueueDetector(100, 60),
			snapshot:   &Snapshot{Queues: []domain.Queue{{ID: "queue-stalled", WorkspaceID: "ws-1", Name: "exports", BacklogDepth: 250, DrainETASeconds: 180, Status: domain.QueueStatusDegraded}}},
			wantType:   domain.IncidentTypeStalledQueue,
			wantQueues: []string{"queue-stalled"},
		},
		{
			name:     "heartbeat gap",
			detector: NewHeartbeatGapDetector(time.Minute),
			snapshot: &Snapshot{Workers: []domain.Worker{{ID: "worker-stale", WorkspaceID: "ws-1", LastHeartbeatAt: time.Now().Add(-4 * time.Minute)}}},
			wantType: domain.IncidentTypeHeartbeatGap,
		},
		{
			name:     "dead letter surge",
			detector: NewDeadLetterSurgeDetector(nil, 10),
			snapshot: &Snapshot{Queues: []domain.Queue{{ID: "queue-dl", WorkspaceID: "ws-1", Name: "notifications", SourceMetadata: map[string]interface{}{"dead_lettered_count": 50}}}},
			wantType: domain.IncidentTypeDeadLetterSurge,
			wantQueues: []string{"queue-dl"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			incidents, err := tt.detector.Detect(context.Background(), tt.snapshot)
			if err != nil {
				t.Fatalf("detect: %v", err)
			}
			if len(incidents) != 1 {
				t.Fatalf("expected 1 incident, got %d", len(incidents))
			}

			incident := incidents[0]
			if incident.IncType != tt.wantType {
				t.Fatalf("unexpected incident type: got %s want %s", incident.IncType, tt.wantType)
			}
			if incident.Status != domain.IncidentStatusActive {
				t.Fatalf("unexpected incident status: %s", incident.Status)
			}
			if len(incident.Findings) == 0 || incident.Findings[0].Summary == "" {
				t.Fatalf("expected findings, got %+v", incident.Findings)
			}
			if len(tt.wantQueues) > 0 {
				if len(incident.QueueIDs) != len(tt.wantQueues) || incident.QueueIDs[0] != tt.wantQueues[0] {
					t.Fatalf("unexpected queue ids: %+v", incident.QueueIDs)
				}
			}
		})
	}
}
