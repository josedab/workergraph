// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func seedStores(t *testing.T) (*memory.Store, *Parser) {
	t.Helper()
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Now().UTC()

	queues := []domain.Queue{
		{ID: "q-1", WorkspaceID: "ws-1", Name: "payments", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusDegraded, RiskScore: 80, BacklogDepth: 500, RetryRate: 0.15},
		{ID: "q-2", WorkspaceID: "ws-1", Name: "emails", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusHealthy, RiskScore: 20, BacklogDepth: 10, RetryRate: 0.0},
	}
	for _, q := range queues {
		if err := store.UpsertQueue(ctx, q); err != nil {
			t.Fatalf("upsert queue: %v", err)
		}
	}

	workers := []domain.Worker{
		{ID: "w-1", WorkspaceID: "ws-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Region: "us-east-1", Status: domain.WorkerStatusBusy, LastHeartbeatAt: now},
		{ID: "w-2", WorkspaceID: "ws-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Region: "us-east-1", Status: domain.WorkerStatusOffline, LastHeartbeatAt: now},
	}
	for _, w := range workers {
		if err := store.UpsertWorker(ctx, w); err != nil {
			t.Fatalf("upsert worker: %v", err)
		}
	}

	incident := domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: now,
	}
	if err := store.UpsertIncident(ctx, incident); err != nil {
		t.Fatalf("upsert incident: %v", err)
	}

	parser := NewParser(store, store, store)
	return store, parser
}

func TestParseEmptyQuery(t *testing.T) {
	_, parser := seedStores(t)
	result, err := parser.Parse(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Intent != "unknown" {
		t.Fatalf("expected intent 'unknown', got %q", result.Intent)
	}
	if result.Summary == "" {
		t.Fatal("expected non-empty summary for empty query")
	}
}

func TestParseKeywordMatches(t *testing.T) {
	_, parser := seedStores(t)
	ctx := context.Background()

	tests := []struct {
		name       string
		query      string
		wantIntent string
	}{
		{name: "degraded queues", query: "show degraded queues", wantIntent: "list_degraded_queues"},
		{name: "stalled queues", query: "are there any stalled queues?", wantIntent: "list_stalled_queues"},
		{name: "retry rate", query: "what is the retry rate?", wantIntent: "retry_rate"},
		{name: "backlog status", query: "backlog status please", wantIntent: "backlog_status"},
		{name: "worker status", query: "worker status", wantIntent: "worker_status"},
		{name: "incidents", query: "show me active incidents", wantIntent: "list_incidents"},
		{name: "queue status", query: "queue health status", wantIntent: "queue_status"},
		{name: "high risk", query: "show risky queues", wantIntent: "high_risk_queues"},
		{name: "critical", query: "show sev1 critical alerts", wantIntent: "critical_incidents"},
		{name: "summary", query: "system summary", wantIntent: "system_summary"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result, err := parser.Parse(ctx, tt.query)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Intent != tt.wantIntent {
				t.Fatalf("expected intent %q, got %q", tt.wantIntent, result.Intent)
			}
			if result.Confidence <= 0 {
				t.Fatalf("expected positive confidence, got %f", result.Confidence)
			}
		})
	}
}

func TestParseConfidenceCalculation(t *testing.T) {
	_, parser := seedStores(t)
	ctx := context.Background()

	// "degraded" has length 8, query "degraded" has length 8
	// confidence = 8 / (8+1) = 0.888...
	result, err := parser.Parse(ctx, "degraded")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expectedConf := 8.0 / 9.0
	if result.Confidence < expectedConf-0.01 || result.Confidence > expectedConf+0.01 {
		t.Fatalf("expected confidence ~%.3f, got %.3f", expectedConf, result.Confidence)
	}

	// Confidence should be capped at 1.0
	if result.Confidence > 1.0 {
		t.Fatalf("confidence should be capped at 1.0, got %f", result.Confidence)
	}
}

func TestParseAmbiguousMultiMatch(t *testing.T) {
	_, parser := seedStores(t)
	ctx := context.Background()

	// "queue status health" matches both queue_status (keywords: queue, status, health)
	// and other patterns. The highest score should win.
	result, err := parser.Parse(ctx, "queue status health")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should pick queue_status since it matches all three keywords
	if result.Intent != "queue_status" {
		t.Fatalf("expected intent 'queue_status', got %q", result.Intent)
	}
}

func TestParseUnknownQuery(t *testing.T) {
	_, parser := seedStores(t)
	result, err := parser.Parse(context.Background(), "tell me a joke")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Intent != "unknown" {
		t.Fatalf("expected intent 'unknown', got %q", result.Intent)
	}
	if result.Confidence != 0 {
		t.Fatalf("expected confidence 0 for unknown, got %f", result.Confidence)
	}
}

func TestSuggestionsEmpty(t *testing.T) {
	_, parser := seedStores(t)
	suggestions := parser.Suggestions("")
	if len(suggestions) == 0 {
		t.Fatal("expected suggestions for empty prefix")
	}
}

func TestSuggestionsFiltered(t *testing.T) {
	_, parser := seedStores(t)
	suggestions := parser.Suggestions("degraded")
	if len(suggestions) < 1 {
		t.Fatalf("expected at least 1 suggestion for 'degraded', got %d", len(suggestions))
	}

	suggestions = parser.Suggestions("xyz-no-match")
	if len(suggestions) != 0 {
		t.Fatalf("expected 0 suggestions for 'xyz-no-match', got %d", len(suggestions))
	}
}
