// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestEntitiesJSONRoundTrip(t *testing.T) {
	t.Parallel()
	now := time.Date(2025, 5, 2, 10, 30, 0, 0, time.UTC)
	later := now.Add(5 * time.Minute)

	tests := []struct {
		name   string
		value  any
		target func() any
	}{
		{
			name: "queue",
			value: domain.Queue{
				ID:              "queue-1",
				WorkspaceID:     "ws-1",
				Name:            "critical-payments",
				Technology:      domain.TechnologySidekiq,
				Environment:     "prod",
				Status:          domain.QueueStatusDegraded,
				RiskScore:       92.5,
				BacklogDepth:    1200,
				RetryRate:       0.42,
				DrainETASeconds: 300,
				OwnerID:         "team-platform",
				PolicyIDs:       []string{"policy-1", "policy-2"},
				SourceMetadata:  map[string]any{"dead_lettered_count": 7.0, "service": "payments-api"},
				CreatedAt:       now,
				UpdatedAt:       later,
			},
			target: func() any { return &domain.Queue{} },
		},
		{
			name: "job",
			value: domain.Job{
				ID:                    "job-1",
				WorkspaceID:           "ws-1",
				QueueID:               "queue-1",
				JobType:               "sync_customer_invoice",
				Status:                domain.JobStatusRunning,
				CorrelationID:         "corr-123",
				PayloadClassification: "restricted",
				CreatedAt:             now,
				UpdatedAt:             later,
			},
			target: func() any { return &domain.Job{} },
		},
		{
			name: "attempt",
			value: domain.Attempt{
				ID:            "attempt-1",
				WorkspaceID:   "ws-1",
				JobID:         "job-1",
				WorkerID:      "worker-1",
				Number:        2,
				Status:        domain.AttemptStatusFailed,
				StartedAt:     now,
				EndedAt:       later,
				FailureReason: "dependency timeout",
				Dependency:    "billing-api",
			},
			target: func() any { return &domain.Attempt{} },
		},
		{
			name: "worker",
			value: domain.Worker{
				ID:              "worker-1",
				WorkspaceID:     "ws-1",
				PoolID:          "pool-1",
				Technology:      domain.TechnologyBullMQ,
				Host:            "worker-1.internal",
				Region:          "us-east-1",
				Status:          domain.WorkerStatusBusy,
				Occupancy:       0.81,
				LastHeartbeatAt: later,
			},
			target: func() any { return &domain.Worker{} },
		},
		{
			name: "incident",
			value: domain.Incident{
				ID:          "incident-1",
				WorkspaceID: "ws-1",
				IncType:     domain.IncidentTypeRetryStorm,
				Severity:    domain.IncidentSeveritySEV2,
				Status:      domain.IncidentStatusActive,
				QueueIDs:    []string{"queue-1", "queue-2"},
				FirstSeenAt: now,
				ResolvedAt:  later,
				Findings: []domain.Finding{{
					Summary:      "Queue queue-1 retry rate is 42%",
					Confidence:   0.93,
					EvidenceRefs: []string{"queue:queue-1", "metric:retry_rate:0.42"},
				}},
			},
			target: func() any { return &domain.Incident{} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			payload, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatalf("marshal %s: %v", tt.name, err)
			}

			entity := tt.target()
			if err := json.Unmarshal(payload, entity); err != nil {
				t.Fatalf("unmarshal %s: %v", tt.name, err)
			}

			got := reflect.ValueOf(entity).Elem().Interface()
			if !reflect.DeepEqual(tt.value, got) {
				t.Fatalf("round trip mismatch for %s:\n got: %#v\nwant: %#v", tt.name, got, tt.value)
			}
		})
	}
}
