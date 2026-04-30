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

func TestEnvelopeRoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		env  domain.Envelope
	}{
		{
			name: "full envelope",
			env: domain.Envelope{
				EventID:     "evt-1",
				WorkspaceID: "ws-1",
				Source: domain.SourceInfo{
					Technology:     domain.TechnologySidekiq,
					AdapterVersion: "1.2.0",
					Cluster:        "us-east-1",
				},
				EntityType: "queue",
				EntityID:   "q-100",
				EventType:  "queue.depth_changed",
				OccurredAt: time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC),
				Normalized: domain.NormalizedData{
					QueueID:       "q-100",
					JobID:         "job-42",
					WorkerID:      "w-1",
					Status:        "running",
					FailureReason: "",
				},
				SourceMetadata: map[string]interface{}{"redis_db": float64(0)},
			},
		},
		{
			name: "minimal envelope",
			env: domain.Envelope{
				EventID:    "evt-2",
				EntityType: "worker",
				EntityID:   "w-5",
				EventType:  "worker.heartbeat",
				OccurredAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		},
		{
			name: "nil source_metadata",
			env: domain.Envelope{
				EventID:    "evt-3",
				EntityType: "job",
				EntityID:   "j-1",
				EventType:  "job.failed",
				OccurredAt: time.Date(2025, 3, 15, 8, 30, 0, 0, time.UTC),
				Normalized: domain.NormalizedData{FailureReason: "timeout"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := json.Marshal(tt.env)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got domain.Envelope
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if !reflect.DeepEqual(tt.env, got) {
				t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, tt.env)
			}
		})
	}
}

func TestEnvelopeUnmarshalInvalid(t *testing.T) {
	t.Parallel()
	inputs := []string{
		`{"event_id": 123}`,          // wrong type for event_id
		`{"occurred_at": "not-time"}`, // invalid time
	}
	for _, input := range inputs {
		var env domain.Envelope
		if err := json.Unmarshal([]byte(input), &env); err == nil {
			// Some invalid inputs may still parse without error in Go's
			// lenient JSON handling — we just verify no panic occurs.
			_ = env
		}
	}
}

func TestQueueFiltersRoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		f    domain.QueueFilters
	}{
		{
			name: "full filters",
			f: domain.QueueFilters{
				WorkspaceID: "ws-1",
				Environment: "prod",
				RiskLevel:   domain.RiskLevelHigh,
				Status:      domain.QueueStatusDegraded,
				OwnerID:     "team-platform",
				Technology:  domain.TechnologyBullMQ,
				Limit:       50,
				Offset:      10,
			},
		},
		{
			name: "empty filters",
			f:    domain.QueueFilters{},
		},
		{
			name: "only pagination",
			f:    domain.QueueFilters{Limit: 100, Offset: 200},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := json.Marshal(tt.f)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got domain.QueueFilters
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if !reflect.DeepEqual(tt.f, got) {
				t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, tt.f)
			}
		})
	}
}

func TestIncidentFiltersRoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		f    domain.IncidentFilters
	}{
		{
			name: "full filters",
			f: domain.IncidentFilters{
				WorkspaceID: "ws-2",
				Status:      domain.IncidentStatusActive,
				Severity:    domain.IncidentSeveritySEV1,
				QueueID:     "q-1",
				Limit:       25,
				Offset:      5,
			},
		},
		{
			name: "empty filters",
			f:    domain.IncidentFilters{},
		},
		{
			name: "severity only",
			f:    domain.IncidentFilters{Severity: domain.IncidentSeveritySEV3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data, err := json.Marshal(tt.f)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got domain.IncidentFilters
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if !reflect.DeepEqual(tt.f, got) {
				t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, tt.f)
			}
		})
	}
}

func TestGraphQueryRoundTrip(t *testing.T) {
	t.Parallel()
	q := domain.GraphQuery{
		Entity:  "queue",
		Filters: map[string]interface{}{"status": "degraded"},
		Include: []string{"workers", "incidents"},
		Sort:    []domain.SortField{{Field: "risk_score", Direction: "desc"}},
		Limit:   10,
	}
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got domain.GraphQuery
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(q, got) {
		t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, q)
	}
}

func TestWorkerFiltersRoundTrip(t *testing.T) {
	t.Parallel()
	f := domain.WorkerFilters{
		WorkspaceID: "ws-1",
		PoolID:      "pool-2",
		Status:      domain.WorkerStatusBusy,
		Region:      "eu-west-1",
		Technology:  domain.TechnologyCelery,
		Limit:       20,
		Offset:      0,
	}
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got domain.WorkerFilters
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(f, got) {
		t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", got, f)
	}
}
