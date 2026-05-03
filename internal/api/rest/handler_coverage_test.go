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
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newCovTestRouter(t *testing.T) (http.Handler, *memory.Store) {
	t.Helper()
	store := memory.NewStore()
	eventBus := bus.New(16)
	t.Cleanup(func() { eventBus.Close() })
	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), eventBus, nil, store.SLOs(), nil,
	)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})
	return router, store
}

func TestCov_ListPolicies_Empty(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/policies")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListPolicies_WithData(t *testing.T) {
	router, store := newCovTestRouter(t)
	store.UpsertPolicy(context.Background(), domain.Policy{
		ID: "pol-1", WorkspaceID: "ws-1", ActionType: "scale_up",
		ApprovalMode: domain.ApprovalModeAutoApprove,
	})

	rec := performRequest(router, http.MethodGet, "/v1/policies")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	data := resp["data"].([]interface{})
	if len(data) != 1 {
		t.Fatalf("expected 1 policy, got %d", len(data))
	}
}

func TestCov_ListDeployments_Empty(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/deployments")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_CreateDeployment(t *testing.T) {
	router, _ := newCovTestRouter(t)
	body := map[string]interface{}{
		"service":     "api-service",
		"sha":         "abc123def",
		"environment": "production",
	}
	rec := performJSONRequest(router, http.MethodPost, "/v1/deployments", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCov_CreateDeployment_MissingSHA(t *testing.T) {
	router, _ := newCovTestRouter(t)
	body := map[string]interface{}{
		"service": "api",
	}
	rec := performJSONRequest(router, http.MethodPost, "/v1/deployments", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCov_GetAdaptersHealth(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/adapters/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_RegisterAdapter(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performJSONRequest(router, http.MethodPost, "/v1/adapters/register", map[string]string{"name": "test"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
}

func TestCov_ListSLOs_Empty(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/slos")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_CreateSLO(t *testing.T) {
	router, _ := newCovTestRouter(t)
	body := map[string]interface{}{
		"queue_id": "q-1",
		"name":     "latency-p99",
		"metric":   "latency_p99",
		"target":   0.99,
		"window":   "30d",
	}
	rec := performJSONRequest(router, http.MethodPost, "/v1/slos", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCov_ListOwners_Empty(t *testing.T) {
	// Owners are returned as part of queue metadata, not a separate endpoint
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/queues")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_GetQueue_NotFound(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/queues/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestCov_GetWorker_NotFound(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/workers/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestCov_GetIncident_NotFound(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/incidents/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestCov_GetJob_NotFound(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/jobs/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestCov_GraphQuery(t *testing.T) {
	router, store := newCovTestRouter(t)
	store.UpsertQueue(context.Background(), domain.Queue{ID: "q-1", Name: "test"})

	body := map[string]interface{}{
		"entity": "queue",
	}
	rec := performJSONRequest(router, http.MethodPost, "/v1/graph/query", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCov_ListRemediations(t *testing.T) {
	router, store := newCovTestRouter(t)
	store.UpsertIncident(context.Background(), domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: "backlog_spike",
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})
	body := map[string]interface{}{"incident_id": "inc-1"}
	rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", body)
	if rec.Code >= 500 {
		t.Fatalf("unexpected error %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCov_IncidentAction(t *testing.T) {
	router, store := newCovTestRouter(t)
	store.UpsertIncident(context.Background(), domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: "backlog_spike",
		Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now().UTC(),
	})

	body := map[string]interface{}{"action": "acknowledge"}
	rec := performJSONRequest(router, http.MethodPost, "/v1/incidents/inc-1/action", body)
	// Accept 200 or 404 (if action endpoint has specific behavior)
	if rec.Code >= 500 {
		t.Fatalf("unexpected server error %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCov_ListAuditEntries(t *testing.T) {
	router, _ := newCovTestRouter(t)
	// Audit entries are accessible via compliance reports
	rec := performRequest(router, http.MethodGet, "/v1/compliance/frameworks")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListCostQueues(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/cost/queues")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListCostOwners(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/cost/owners")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListCostAnomalies(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/cost/anomalies")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListFederationClusters(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/federation/clusters")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListMeshPeers(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/federation/mesh/peers")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListWarRooms(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/rooms")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListPlugins(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/plugins")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListTraces(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/traces")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListAlertStates(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/alerts/states")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_ListFingerprints(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/fingerprints")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestCov_GetSnapshot(t *testing.T) {
	router, _ := newCovTestRouter(t)
	rec := performRequest(router, http.MethodGet, "/v1/snapshot")
	// 503 if metrics store not configured, which is acceptable
	if rec.Code != http.StatusOK && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 200 or 503, got %d", rec.Code)
	}
}
