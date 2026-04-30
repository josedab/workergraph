// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graphql

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestDetectSubscriptionType(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  subscriptionType
	}{
		{name: "empty query", query: "", want: subAll},
		{name: "queueStatusChanged", query: "subscription { queueStatusChanged { queueId status } }", want: subQueueStatusChanged},
		{name: "newIncident", query: "subscription { newIncident { incidentId } }", want: subNewIncident},
		{name: "workerPoolScaled", query: "subscription { workerPoolScaled { workerId } }", want: subWorkerPoolScaled},
		{name: "unknown subscription", query: "subscription { somethingElse { id } }", want: subAll},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := detectSubscriptionType(tt.query)
			if got != tt.want {
				t.Fatalf("detectSubscriptionType(%q) = %d, want %d", tt.query, got, tt.want)
			}
		})
	}
}

func TestMapEnvelopeToSubscription(t *testing.T) {
	now := time.Now().UTC()
	queueEnvelope := domain.Envelope{
		EventID:    "evt-1",
		EntityType: "queue",
		EntityID:   "q-1",
		EventType:  "status_changed",
		OccurredAt: now,
		Normalized: domain.NormalizedData{Status: "degraded"},
		SourceMetadata: map[string]interface{}{"key": "val"},
	}
	incidentEnvelope := domain.Envelope{
		EventID:    "evt-2",
		EntityType: "incident",
		EntityID:   "inc-1",
		EventType:  "created",
		OccurredAt: now,
		SourceMetadata: map[string]interface{}{"severity": "sev1"},
	}
	workerEnvelope := domain.Envelope{
		EventID:    "evt-3",
		EntityType: "worker",
		EntityID:   "w-1",
		EventType:  "scaled",
		OccurredAt: now,
		Normalized: domain.NormalizedData{Status: "busy"},
	}

	tests := []struct {
		name     string
		envelope domain.Envelope
		subType  subscriptionType
		wantNil  bool
		wantKey  string
	}{
		{name: "queue status changed - queue entity", envelope: queueEnvelope, subType: subQueueStatusChanged, wantKey: "queueStatusChanged"},
		{name: "queue status changed - non-queue entity", envelope: incidentEnvelope, subType: subQueueStatusChanged, wantNil: true},
		{name: "new incident - incident entity", envelope: incidentEnvelope, subType: subNewIncident, wantKey: "newIncident"},
		{name: "new incident - non-incident entity", envelope: queueEnvelope, subType: subNewIncident, wantNil: true},
		{name: "worker pool scaled - worker entity", envelope: workerEnvelope, subType: subWorkerPoolScaled, wantKey: "workerPoolScaled"},
		{name: "worker pool scaled - non-worker entity", envelope: queueEnvelope, subType: subWorkerPoolScaled, wantNil: true},
		{name: "all - any entity", envelope: queueEnvelope, subType: subAll, wantKey: "event"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := mapEnvelopeToSubscription(tt.envelope, tt.subType)
			if tt.wantNil {
				if result != nil {
					t.Fatalf("expected nil, got %+v", result)
				}
				return
			}
			if result == nil {
				t.Fatal("expected non-nil result")
			}
			if _, ok := result[tt.wantKey]; !ok {
				t.Fatalf("expected key %q in result, got keys: %v", tt.wantKey, keys(result))
			}
			inner := result[tt.wantKey].(map[string]interface{})
			if inner["eventType"] != tt.envelope.EventType {
				t.Fatalf("expected eventType %q, got %q", tt.envelope.EventType, inner["eventType"])
			}
		})
	}
}

func TestContainsHelper(t *testing.T) {
	tests := []struct {
		s, substr string
		want      bool
	}{
		{"hello world", "world", true},
		{"hello", "xyz", false},
		{"", "x", false},
		{"x", "", true},
	}
	for _, tt := range tests {
		if got := contains(tt.s, tt.substr); got != tt.want {
			t.Fatalf("contains(%q, %q) = %v, want %v", tt.s, tt.substr, got, tt.want)
		}
	}
}

func keys(m map[string]interface{}) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}
