package rest_test

import (
	"bytes"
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
	incident := domain.Incident{ID: "incident-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm, Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive, QueueIDs: []string{"queue-1"}, FirstSeenAt: now, Findings: []domain.Finding{{Summary: "High retry rate detected", Confidence: 0.95, EvidenceRefs: []string{"metric:retry_rate"}}}}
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

	handler := rest.NewHandler(store.Queues(), store.Jobs(), store.Attempts(), store.Workers(), store.WorkerPools(), store.Incidents(), store.Policies(), store.Remediations(), store.Deployments(), store.Owners(), store.Audit(), store.Graph(), adapter.NewRegistry(), nil, nil, nil, nil)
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

	t.Run("GET /v1/incidents/{incident_id}", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents/incident-1")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data         domain.Incident          `json:"data"`
			Remediations []domain.RemediationPlan `json:"remediations"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if response.Data.ID != incident.ID {
			t.Fatalf("unexpected incident detail: %+v", response.Data)
		}
	})

	t.Run("GET /v1/incidents/nonexistent returns 404", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents/nonexistent")
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body=%s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("GET /v1/incidents with status filter", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents?status=resolved")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d", recorder.Code)
		}
		var response struct {
			Data []domain.Incident `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data) != 0 {
			t.Fatalf("expected 0 resolved incidents, got %d", len(response.Data))
		}
	})

	t.Run("GET /v1/incidents with severity filter", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents?severity=sev2")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d", recorder.Code)
		}
		var response struct {
			Data []domain.Incident `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data) != 1 {
			t.Fatalf("expected 1 sev2 incident, got %d", len(response.Data))
		}
	})

	t.Run("GET /v1/incidents with invalid pagination", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/incidents?limit=abc")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("GET /v1/policies", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/policies")
		if recorder.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d body=%s", recorder.Code, recorder.Body.String())
		}
		var response struct {
			Data []domain.Policy `json:"data"`
		}
		decodeJSON(t, recorder.Body.Bytes(), &response)
		if len(response.Data) != 1 || response.Data[0].ID != policy.ID {
			t.Fatalf("unexpected policies response: %+v", response.Data)
		}
	})

	t.Run("POST /v1/remediations/plan", func(t *testing.T) {
		body := map[string]interface{}{
			"incident_id": "incident-1",
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "queue-1", "parameters": map[string]interface{}{"reason": "test"}},
			},
		}
		recorder := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body=%s", recorder.Code, recorder.Body.String())
		}
		var plan domain.RemediationPlan
		decodeJSON(t, recorder.Body.Bytes(), &plan)
		if plan.IncidentID != "incident-1" || plan.Status != "approval_required" {
			t.Fatalf("unexpected plan: %+v", plan)
		}
	})

	t.Run("POST /v1/remediations/plan with missing incident_id", func(t *testing.T) {
		body := map[string]interface{}{
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "queue-1", "parameters": map[string]interface{}{}},
			},
		}
		recorder := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("POST /v1/remediations/plan with empty actions", func(t *testing.T) {
		body := map[string]interface{}{
			"incident_id":       "incident-1",
			"requested_actions": []map[string]interface{}{},
		}
		recorder := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("POST /v1/remediations/plan with invalid action type", func(t *testing.T) {
		body := map[string]interface{}{
			"incident_id": "incident-1",
			"requested_actions": []map[string]interface{}{
				{"type": "invalid_action", "target": "queue-1", "parameters": map[string]interface{}{}},
			},
		}
		recorder := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("POST /v1/remediations/plan with invalid body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/remediations/plan", bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	// Create a plan to test approval
	var planID string
	t.Run("setup: create plan for approval", func(t *testing.T) {
		body := map[string]interface{}{
			"incident_id": "incident-1",
			"requested_actions": []map[string]interface{}{
				{"type": "resume_queue", "target": "queue-1", "parameters": map[string]interface{}{"reason": "approval test"}},
			},
		}
		recorder := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
		if recorder.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", recorder.Code)
		}
		var plan domain.RemediationPlan
		decodeJSON(t, recorder.Body.Bytes(), &plan)
		planID = plan.ID
	})

	t.Run("POST /v1/remediations/{id}/approve", func(t *testing.T) {
		recorder := performRequest(router, http.MethodPost, "/v1/remediations/"+planID+"/approve")
		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", recorder.Code, recorder.Body.String())
		}
		var plan domain.RemediationPlan
		decodeJSON(t, recorder.Body.Bytes(), &plan)
		if plan.Status != "approved" {
			t.Fatalf("expected approved status, got %s", plan.Status)
		}
	})

	t.Run("POST /v1/remediations/nonexistent/approve returns 404", func(t *testing.T) {
		recorder := performRequest(router, http.MethodPost, "/v1/remediations/nonexistent/approve")
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d body=%s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("GET /v1/queues/nonexistent returns 404", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/queues/nonexistent")
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", recorder.Code)
		}
	})

	t.Run("GET /v1/jobs/nonexistent returns 404", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/jobs/nonexistent")
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", recorder.Code)
		}
	})

	t.Run("GET /v1/queues with invalid pagination", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/queues?limit=abc")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("GET /v1/workers with invalid pagination", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/workers?offset=xyz")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", recorder.Code)
		}
	})

	t.Run("POST /v1/adapters/register", func(t *testing.T) {
		recorder := performRequest(router, http.MethodPost, "/v1/adapters/register")
		if recorder.Code != http.StatusAccepted {
			t.Fatalf("expected 202, got %d", recorder.Code)
		}
	})

	t.Run("GET /v1/adapters/health", func(t *testing.T) {
		recorder := performRequest(router, http.MethodGet, "/v1/adapters/health")
		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recorder.Code)
		}
	})
}

func performRequest(handler http.Handler, method, target string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	handler.ServeHTTP(recorder, req)
	return recorder
}

func performJSONRequest(handler http.Handler, method, target string, body interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decodeJSON(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("decode json: %v", err)
	}
}
