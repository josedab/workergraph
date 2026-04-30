// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func seedExtendedStores(t *testing.T) (*memory.Store, *Parser) {
	t.Helper()
	ctx := context.Background()
	store := memory.NewStore()

	queues := []domain.Queue{
		{ID: "q-1", WorkspaceID: "ws-1", Name: "payments", Environment: "production", Status: domain.QueueStatusDegraded, RiskScore: 80, BacklogDepth: 500, RetryRate: 0.25, DrainETASeconds: 120, SourceMetadata: map[string]interface{}{"dead_lettered_count": 5}},
		{ID: "q-2", WorkspaceID: "ws-1", Name: "emails", Environment: "staging", Status: domain.QueueStatusHealthy, RiskScore: 20, BacklogDepth: 0, RetryRate: 0.0, DrainETASeconds: 0},
		{ID: "q-3", WorkspaceID: "ws-1", Name: "orders", Environment: "prod", Status: domain.QueueStatusStalled, RiskScore: 95, BacklogDepth: 1000, RetryRate: 0.40, DrainETASeconds: 600, SourceMetadata: map[string]interface{}{"dead_lettered_count": 12}},
	}
	for _, q := range queues {
		if err := store.UpsertQueue(ctx, q); err != nil {
			t.Fatalf("upsert queue: %v", err)
		}
	}

	workers := []domain.Worker{
		{ID: "w-1", WorkspaceID: "ws-1", PoolID: "pool-a", Status: domain.WorkerStatusBusy},
		{ID: "w-2", WorkspaceID: "ws-1", PoolID: "pool-a", Status: domain.WorkerStatusIdle},
		{ID: "w-3", WorkspaceID: "ws-1", PoolID: "pool-b", Status: domain.WorkerStatusOffline},
	}
	for _, w := range workers {
		if err := store.UpsertWorker(ctx, w); err != nil {
			t.Fatalf("upsert worker: %v", err)
		}
	}

	incidents := []domain.Incident{
		{ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth, Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive, QueueIDs: []string{"q-1"}},
		{ID: "inc-2", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive, QueueIDs: []string{"q-3"}},
	}
	for _, inc := range incidents {
		if err := store.UpsertIncident(ctx, inc); err != nil {
			t.Fatalf("upsert incident: %v", err)
		}
	}

	parser := NewParser(store, store, store)
	return store, parser
}

func TestHandleDegradedQueues(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleDegradedQueues(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	queues, ok := result.Data.([]domain.Queue)
	if !ok {
		t.Fatalf("expected []domain.Queue, got %T", result.Data)
	}
	if len(queues) != 1 || queues[0].ID != "q-1" {
		t.Fatalf("expected 1 degraded queue (q-1), got %d", len(queues))
	}
	if result.Summary == "" {
		t.Fatal("expected non-empty summary")
	}
}

func TestHandleStalledQueues(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleStalledQueues(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	queues := result.Data.([]domain.Queue)
	if len(queues) != 1 || queues[0].ID != "q-3" {
		t.Fatalf("expected 1 stalled queue (q-3), got %d", len(queues))
	}
}

func TestHandleIncidents(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleIncidents(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	incidents := result.Data.([]domain.Incident)
	if len(incidents) != 2 {
		t.Fatalf("expected 2 active incidents, got %d", len(incidents))
	}
}

func TestHandleCriticalIncidents(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleCriticalIncidents(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	incidents := result.Data.([]domain.Incident)
	if len(incidents) != 1 {
		t.Fatalf("expected 1 SEV1 incident, got %d", len(incidents))
	}
	if incidents[0].Severity != domain.IncidentSeveritySEV1 {
		t.Fatalf("expected SEV1, got %s", incidents[0].Severity)
	}
}

func TestHandleRetryRate(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleRetryRate(ctx, parser, "what is the retry rate?")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Data is a slice of an unexported struct; use encoding/json round-trip
	data, _ := json.Marshal(result.Data)
	var items []map[string]interface{}
	json.Unmarshal(data, &items)
	if len(items) != 2 {
		t.Fatalf("expected 2 queues with non-zero retry rates, got %d", len(items))
	}
}

func TestHandleSystemSummary(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleSystemSummary(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	summary, ok := result.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map, got %T", result.Data)
	}
	if summary["total_queues"] != 3 {
		t.Fatalf("expected 3 queues, got %v", summary["total_queues"])
	}
	if summary["total_workers"] != 3 {
		t.Fatalf("expected 3 workers, got %v", summary["total_workers"])
	}
	if summary["active_incidents"] != 2 {
		t.Fatalf("expected 2 active incidents, got %v", summary["active_incidents"])
	}
}

func TestHandleProductionQueues(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	t.Run("all production queues", func(t *testing.T) {
		result, err := handleProductionQueues(ctx, parser, "show production queues")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		queues := result.Data.([]domain.Queue)
		// q-1 has "production", q-3 has "prod" - both match
		if len(queues) != 2 {
			t.Fatalf("expected 2 production queues, got %d", len(queues))
		}
	})

	t.Run("degraded production queues", func(t *testing.T) {
		result, err := handleProductionQueues(ctx, parser, "show degraded production queues")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		queues := result.Data.([]domain.Queue)
		if len(queues) != 1 || queues[0].ID != "q-1" {
			t.Fatalf("expected 1 degraded prod queue, got %d", len(queues))
		}
	})

	t.Run("production with retry threshold", func(t *testing.T) {
		result, err := handleProductionQueues(ctx, parser, "production queues with retry rate above 30%")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		queues := result.Data.([]domain.Queue)
		// q-3 has RetryRate 0.40 (40%) which is above 30%
		if len(queues) != 1 || queues[0].ID != "q-3" {
			t.Fatalf("expected 1 queue above 30%% retry, got %d", len(queues))
		}
	})
}

func TestHandleDeadLetterQueues(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleDeadLetterQueues(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, _ := json.Marshal(result.Data)
	var items []map[string]interface{}
	json.Unmarshal(data, &items)
	if len(items) != 2 {
		t.Fatalf("expected 2 queues with DLQ messages, got %d", len(items))
	}
}

func TestHandleCapacityStatus(t *testing.T) {
	_, parser := seedExtendedStores(t)
	ctx := context.Background()

	result, err := handleCapacityStatus(ctx, parser, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	data, _ := json.Marshal(result.Data)
	var items []map[string]interface{}
	json.Unmarshal(data, &items)
	if len(items) != 3 {
		t.Fatalf("expected 3 capacity entries, got %d", len(items))
	}
}

func TestExtractThreshold(t *testing.T) {
	tests := []struct {
		query string
		want  float64
	}{
		{"retry rate above 20%", 20.0},
		{"retry rate over 50%", 50.0},
		{"retry rate greater than 10", 10.0},
		{"retry rate > 75%", 75.0},
		{"no threshold here", 0.0},
		{"", 0.0},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()
			got := extractThreshold(tt.query)
			if got != tt.want {
				t.Fatalf("extractThreshold(%q) = %f, want %f", tt.query, got, tt.want)
			}
		})
	}
}

func TestHandlersWithEmptyStore(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	parser := NewParser(store, store, store)

	t.Run("degraded queues empty", func(t *testing.T) {
		result, err := handleDegradedQueues(ctx, parser, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		queues := result.Data.([]domain.Queue)
		if len(queues) != 0 {
			t.Fatalf("expected 0 queues, got %d", len(queues))
		}
	})

	t.Run("incidents empty", func(t *testing.T) {
		result, err := handleIncidents(ctx, parser, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		incidents := result.Data.([]domain.Incident)
		if len(incidents) != 0 {
			t.Fatalf("expected 0 incidents, got %d", len(incidents))
		}
	})

	t.Run("system summary empty", func(t *testing.T) {
		result, err := handleSystemSummary(ctx, parser, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		summary := result.Data.(map[string]interface{})
		if summary["total_queues"] != 0 {
			t.Fatalf("expected 0 queues, got %v", summary["total_queues"])
		}
	})

	t.Run("capacity empty", func(t *testing.T) {
		result, err := handleCapacityStatus(ctx, parser, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		data, _ := json.Marshal(result.Data)
		var items []map[string]interface{}
		json.Unmarshal(data, &items)
		if len(items) != 0 {
			t.Fatalf("expected 0 items, got %d", len(items))
		}
	})
}
