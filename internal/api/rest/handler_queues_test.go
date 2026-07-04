// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/metrics"
	"github.com/workergraph/workergraph/internal/store/memory"
	"github.com/workergraph/workergraph/internal/store/replay"
)

func TestListQueues_Pagination(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		store.UpsertQueue(ctx, domain.Queue{
			ID:          string(rune('a' + i)),
			Name:        string(rune('a' + i)),
			Environment: "prod",
			Status:      domain.QueueStatusHealthy,
		})
	}

	t.Run("default list", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		data, ok := resp["data"].([]interface{})
		if !ok {
			t.Fatalf("expected data array, got %+v", resp)
		}
		if len(data) != 5 {
			t.Fatalf("expected 5 queues, got %d", len(data))
		}
	})

	t.Run("with limit", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues?limit=2")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		data := resp["data"].([]interface{})
		if len(data) != 2 {
			t.Fatalf("expected 2 queues with limit, got %d", len(data))
		}
	})

	t.Run("with offset", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues?offset=3")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		data := resp["data"].([]interface{})
		if len(data) != 2 {
			t.Fatalf("expected 2 queues with offset 3, got %d", len(data))
		}
	})
}

func TestGetQueue_FullResponse(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{
		ID:           "q-full",
		Name:         "payments",
		Technology:   domain.TechnologySidekiq,
		Environment:  "production",
		Status:       domain.QueueStatusHealthy,
		BacklogDepth: 42,
		RetryRate:    0.05,
		RiskScore:    0.3,
		OwnerID:      "team-pay",
		PolicyIDs:    []string{"pol-1"},
	})
	store.UpsertOwner(ctx, domain.Owner{ID: "team-pay", TeamName: "Payments"})
	store.UpsertPolicy(ctx, domain.Policy{ID: "pol-1", ActionType: "scale_up"})

	rec := performRequest(router, http.MethodGet, "/v1/queues/q-full")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	data, ok := resp["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected data object, got %+v", resp)
	}
	if data["name"] != "payments" {
		t.Fatalf("expected name payments, got %v", data["name"])
	}

	// Owner should be enriched
	owner, ok := resp["owner"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected owner object, got %+v", resp)
	}
	if owner["team_name"] != "Payments" {
		t.Fatalf("expected owner team_name Payments, got %v", owner["team_name"])
	}

	// Policies should be enriched
	policies, ok := resp["policies"].([]interface{})
	if !ok {
		t.Fatalf("expected policies array, got %+v", resp)
	}
	if len(policies) != 1 {
		t.Fatalf("expected 1 policy, got %d", len(policies))
	}
}

func TestGetQueue_InvalidID(t *testing.T) {
	router, _ := newTestRouter(t)

	rec := performRequest(router, http.MethodGet, "/v1/queues/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetQueueJobs(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-jobs"})
	store.UpsertJob(ctx, domain.Job{ID: "j-1", QueueID: "q-jobs", Status: domain.JobStatusRunning})
	store.UpsertJob(ctx, domain.Job{ID: "j-2", QueueID: "q-jobs", Status: domain.JobStatusFailed})

	// Jobs are accessed via GET /v1/jobs/{job_id}
	rec := performRequest(router, http.MethodGet, "/v1/jobs/j-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	job, _ := resp["job"].(map[string]interface{})
	if job["queue_id"] != "q-jobs" {
		t.Fatalf("expected queue_id q-jobs, got %v", job["queue_id"])
	}
}

func TestListWorkers(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	store.UpsertWorker(ctx, domain.Worker{ID: "w-1", PoolID: "pool-a", Technology: domain.TechnologySidekiq, Status: domain.WorkerStatusBusy})
	store.UpsertWorker(ctx, domain.Worker{ID: "w-2", PoolID: "pool-b", Technology: domain.TechnologyCelery, Status: domain.WorkerStatusIdle})

	rec := performRequest(router, http.MethodGet, "/v1/workers")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetQueueCapacityPlan(t *testing.T) {
	router, _ := newTestRouter(t)

	// Without data, should return 422
	rec := performRequest(router, http.MethodGet, "/v1/queues/q-1/capacity-plan")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

// TestGetQueueCapacityPlan_WithSufficientData is a characterization test
// pinning QueueCapacityPlan's success path (data gathering, worker-state
// aggregation, SLO threshold parsing, and plan generation) before it is
// refactored into named helper functions (LONG-3).
func TestGetQueueCapacityPlan_WithSufficientData(t *testing.T) {
	store := memory.NewStore()
	eventBus := bus.New(16)
	t.Cleanup(func() { eventBus.Close() })
	metricsStore := metrics.NewMetricsStore(24 * time.Hour)
	eventLog := replay.NewEventLog(24 * time.Hour)
	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), eventBus,
		metricsStore, store.SLOs(), eventLog,
	)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-cap-1", WorkspaceID: "ws-1", Status: domain.QueueStatusHealthy})
	store.UpsertWorker(ctx, domain.Worker{ID: "w-1", PoolID: "pool-1", Status: domain.WorkerStatusBusy, Occupancy: 0.5})
	store.UpsertWorker(ctx, domain.Worker{ID: "w-2", PoolID: "pool-1", Status: domain.WorkerStatusBusy, Occupancy: 0.7})

	// Record raw metric points spread across 3 distinct 5-minute buckets
	// within the last 24h, so MetricsStore.Query's raw-point fallback
	// aggregates them into >=3 rollup points.
	now := time.Now().UTC()
	for i, ago := range []time.Duration{3 * time.Hour, 2 * time.Hour, 1 * time.Hour} {
		metricsStore.Record(metrics.MetricPoint{
			Timestamp:    now.Add(-ago),
			QueueID:      "q-cap-1",
			BacklogDepth: 10 + i*5,
			WorkerCount:  2,
		})
	}

	t.Run("generates a plan from historical data", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues/q-cap-1/capacity-plan")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["data"] == nil {
			t.Fatalf("expected non-nil plan data, got %v", resp)
		}
	})

	t.Run("accepts SLO threshold query params", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues/q-cap-1/capacity-plan?max_backlog=100&max_latency_ms=5000")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("ignores unparseable SLO threshold query params", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/queues/q-cap-1/capacity-plan?max_backlog=not-a-number")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestListQueues_WorkspaceIsolation(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-ws1", WorkspaceID: "ws-1", Status: domain.QueueStatusHealthy})
	store.UpsertQueue(ctx, domain.Queue{ID: "q-ws2", WorkspaceID: "ws-2", Status: domain.QueueStatusHealthy})

	// There's no workspace header filtering in REST API by default,
	// but the store supports it via filters
	rec := performRequest(router, http.MethodGet, "/v1/queues")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	data := resp["data"].([]interface{})
	if len(data) != 2 {
		t.Fatalf("expected 2 queues without workspace filter, got %d", len(data))
	}
}

func TestGetJob_FullResponse(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q-1", Name: "payments", OwnerID: "team-pay"})
	store.UpsertOwner(ctx, domain.Owner{ID: "team-pay", TeamName: "Payments"})
	store.UpsertJob(ctx, domain.Job{ID: "j-1", QueueID: "q-1", Status: domain.JobStatusRunning})
	store.UpsertAttempt(ctx, domain.Attempt{ID: "a-1", JobID: "j-1", Number: 1, Status: domain.AttemptStatusRunning})

	rec := performRequest(router, http.MethodGet, "/v1/jobs/j-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp["job"] == nil {
		t.Fatal("expected job in response")
	}
	if resp["attempts"] == nil {
		t.Fatal("expected attempts in response")
	}
	if resp["queue"] == nil {
		t.Fatal("expected queue in response")
	}
}

func TestGetJob_NotFound(t *testing.T) {
	router, _ := newTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/jobs/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}
