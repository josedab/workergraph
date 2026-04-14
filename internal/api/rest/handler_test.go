package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestRESTHandlers(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	now := time.Date(2025, 5, 2, 16, 0, 0, 0, time.UTC)

	queue := domain.Queue{ID: "queue-1", WorkspaceID: "ws-1", Name: "payments", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusDegraded, OwnerID: "payments-team", RiskScore: 90}
	worker := domain.Worker{ID: "worker-1", WorkspaceID: "ws-1", PoolID: "pool-1", Technology: domain.TechnologySidekiq, Host: "worker-1.internal", Region: "us-east-1", Status: domain.WorkerStatusBusy, Occupancy: 0.82, LastHeartbeatAt: now}
	incident := domain.Incident{ID: "incident-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive, QueueIDs: []string{"queue-1"}, FirstSeenAt: now}
	owner := domain.Owner{ID: "payments-team", WorkspaceID: "ws-1", TeamName: "Payments", SlackChannel: "#payments-ops"}
	policy := domain.Policy{ID: "policy-1", WorkspaceID: "ws-1", ActionType: "pause_queue", Scope: "queue", ApprovalMode: domain.ApprovalModeRequireOwner}
	queue.PolicyIDs = []string{policy.ID}

	for _, op := range []struct {
		name string
		fn   func(context.Context) error
	}{
		{name: "queue", fn: func(ctx context.Context) error { return store.UpsertQueue(ctx, queue) }},
		{name: "worker", fn: func(ctx context.Context) error { return store.UpsertWorker(ctx, worker) }},
		{name: "incident", fn: func(ctx context.Context) error { return store.UpsertIncident(ctx, incident) }},
		{name: "owner", fn: func(ctx context.Context) error { return store.UpsertOwner(ctx, owner) }},
		{name: "policy", fn: func(ctx context.Context) error { return store.UpsertPolicy(ctx, policy) }},
	} {
		if err := op.fn(ctx); err != nil {
			t.Fatalf("seed %s: %v", op.name, err)
		}
	}

	handler := rest.NewHandler(store.Queues(), store.Jobs(), store.Attempts(), store.Workers(), store.WorkerPools(), store.Incidents(), store.Policies(), store.Remediations(), store.Deployments(), store.Owners(), store.Audit(), store.Graph(), adapter.NewRegistry())
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	t.Run("GET /v1/queues", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/queues")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data []domain.Queue `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data) != 1 || response.Data[0].ID != queue.ID {
			t.Fatalf("unexpected queues response: %+v", response.Data)
		}
	})

	t.Run("GET /v1/queues/{queue_id}", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/queues/queue-1")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data     domain.Queue    `json:"data"`
			Owner    domain.Owner    `json:"owner"`
			Policies []domain.Policy `json:"policies"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if response.Data.ID != queue.ID || response.Owner.ID != owner.ID || len(response.Policies) != 1 {
			t.Fatalf("unexpected queue detail response: %+v", response)
		}
	})

	t.Run("GET /v1/workers", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/workers")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data struct {
				Workers []domain.Worker     `json:"workers"`
				Pools   []domain.WorkerPool `json:"pools"`
			} `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data.Workers) != 1 || response.Data.Workers[0].ID != worker.ID {
			t.Fatalf("unexpected workers response: %+v", response.Data)
		}
		if len(response.Data.Pools) != 1 || response.Data.Pools[0].ID != worker.PoolID {
			t.Fatalf("unexpected pools response: %+v", response.Data.Pools)
		}
	})

	t.Run("GET /v1/incidents", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data []domain.Incident `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data) != 1 || response.Data[0].ID != incident.ID {
			t.Fatalf("unexpected incidents response: %+v", response.Data)
		}
	})

	t.Run("GET /health", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/health")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Status string `json:"status"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if response.Status != "ok" {
			t.Fatalf("unexpected health response: %+v", response)
		}
	})
}

func performRequest(handler http.Handler, method, target string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decodeJSON(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("decode json: %v", err)
	}
}
