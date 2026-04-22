package rest_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func newTestRouter(t *testing.T) (http.Handler, *memory.Store) {
	t.Helper()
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
	return router, store
}

func doRequest(handler http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	handler.ServeHTTP(rec, req)
	return rec
}

func doJSONRequest(handler http.Handler, method, target string, body interface{}) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)
	return rec
}

func TestCreateWorkspace(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid workspace", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/workspaces", map[string]string{"name": "Test WS", "owner_email": "a@b.com"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing name", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/workspaces", map[string]string{"owner_email": "a@b.com"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestListWorkspaces(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/workspaces")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestInviteToWorkspace(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid invitation", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/workspaces/ws-1/invitations", map[string]string{"email": "b@c.com", "role": "viewer"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing email", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/workspaces/ws-1/invitations", map[string]string{"role": "viewer"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestCreateDeployment(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid deployment", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/deployments", map[string]string{
			"service": "payments", "sha": "abc123", "environment": "production",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing service", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/deployments", map[string]string{"sha": "abc123"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("missing sha", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/deployments", map[string]string{"service": "payments"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestListDeployments(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/deployments")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestSLOCRUD(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Create SLO
	t.Run("create SLO", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/slos", map[string]interface{}{
			"name": "latency-slo", "queue_id": "q-1", "metric": "latency_p99",
			"target": 0.999, "window": "30d",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	// List SLOs
	t.Run("list SLOs", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/slos")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	// Create SLO missing fields
	t.Run("create SLO missing fields", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/slos", map[string]interface{}{"name": "test"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestListIncidentClusters(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/incidents/clusters")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestIncidentAction(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)
	ctx := t
	_ = ctx
	inc := domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Status: domain.IncidentStatusActive, FirstSeenAt: time.Now(),
		Findings: []domain.Finding{{Summary: "test"}},
	}
	store.UpsertIncident(t.Context(), inc)

	t.Run("acknowledge", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/incidents/inc-1/action",
			map[string]string{"action": "acknowledge", "actor": "user-1"})
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("resolve", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/incidents/inc-1/action",
			map[string]string{"action": "resolve", "actor": "user-1"})
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	t.Run("invalid action", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/incidents/inc-1/action",
			map[string]string{"action": "invalid"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("missing action", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/incidents/inc-1/action",
			map[string]string{"actor": "user-1"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("nonexistent incident", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/incidents/nope/action",
			map[string]string{"action": "resolve"})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404", rec.Code)
		}
	})
}

func TestGetIncidentCorrelations(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)
	inc := domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Status: domain.IncidentStatusActive, FirstSeenAt: time.Now(),
		Findings: []domain.Finding{{Summary: "test"}},
	}
	store.UpsertIncident(t.Context(), inc)

	rec := doRequest(router, http.MethodGet, "/v1/incidents/inc-1/correlations")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetIncidentRootCause(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)
	inc := domain.Incident{
		ID: "inc-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Status: domain.IncidentStatusActive, FirstSeenAt: time.Now(),
		QueueIDs: []string{"q-1"},
		Findings: []domain.Finding{{Summary: "test"}},
	}
	store.UpsertIncident(t.Context(), inc)

	rec := doRequest(router, http.MethodGet, "/v1/incidents/inc-1/root-cause")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestQueryNLQ(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid query", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/query", map[string]string{"query": "show queues"})
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty query", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/query", map[string]string{"query": ""})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestQuerySuggestions(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/query/suggestions?q=show")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestGraphQuery(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid graph query", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/graph/query", map[string]interface{}{
			"entity": "queue", "depth": 2,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid payload", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/graph/query", bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestGetSnapshot(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid timestamp", func(t *testing.T) {
		ts := time.Now().UTC().Format(time.RFC3339)
		rec := doRequest(router, http.MethodGet, "/v1/snapshot?at="+ts)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing at", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/snapshot")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("invalid timestamp", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/snapshot?at=not-a-timestamp")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestGetSnapshotDiff(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid params", func(t *testing.T) {
		from := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)
		to := time.Now().UTC().Format(time.RFC3339)
		rec := doRequest(router, http.MethodGet, "/v1/snapshot/diff?from="+from+"&to="+to)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing params", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/snapshot/diff")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestCostEndpoints(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	for _, path := range []string{"/v1/cost/queues", "/v1/cost/owners", "/v1/cost/anomalies"} {
		t.Run("GET "+path, func(t *testing.T) {
			t.Parallel()
			rec := doRequest(router, http.MethodGet, path)
			if rec.Code != http.StatusOK {
				t.Fatalf("got %d, want 200", rec.Code)
			}
		})
	}
}

func TestFederationEndpoints(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("list clusters", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/federation/clusters")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	t.Run("register cluster", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/federation/clusters", map[string]string{
			"name": "cluster-1", "endpoint": "https://c1.example.com",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("global health", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/federation/health")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	t.Run("aggregated incidents", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/federation/incidents")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})
}

func TestQueueMetrics(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/queues/q-1/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestQueueForecast(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	// Without enough data points, should return 422
	rec := doRequest(router, http.MethodGet, "/v1/queues/q-1/forecast")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestValidatePlaybook(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("valid playbook", func(t *testing.T) {
		yamlBody := []byte(`name: test-playbook
description: A test playbook
trigger:
  event: incident_created
  severity: sev1
steps:
  - action: notify
    target: "#ops"
`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks/validate", bytes.NewReader(yamlBody))
		req.Header.Set("Content-Type", "application/yaml")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks/validate", bytes.NewReader([]byte{}))
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestListPlaybookExecutions(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/v1/playbooks/executions")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetSLO(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Create an SLO first
	doJSONRequest(router, http.MethodPost, "/v1/slos", map[string]interface{}{
		"id": "slo-test-1", "name": "latency-slo", "queue_id": "q-1", "metric": "latency_p99",
		"target": 0.999, "window": "30d",
	})

	t.Run("get existing SLO", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/slos/slo-test-1")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		data, ok := resp["data"].(map[string]interface{})
		if !ok || data["id"] != "slo-test-1" {
			t.Fatalf("unexpected response: %v", resp)
		}
	})

	t.Run("get nonexistent SLO", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/slos/nonexistent")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestDeleteSLO(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Create an SLO first
	doJSONRequest(router, http.MethodPost, "/v1/slos", map[string]interface{}{
		"id": "slo-del-1", "name": "to-delete", "queue_id": "q-1", "metric": "latency_p99",
		"target": 0.999,
	})

	t.Run("delete existing SLO", func(t *testing.T) {
		rec := doRequest(router, http.MethodDelete, "/v1/slos/slo-del-1")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("verify deleted", func(t *testing.T) {
		rec := doRequest(router, http.MethodGet, "/v1/slos/slo-del-1")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404 after delete; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestMetricsEndpoint(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)
	rec := doRequest(router, http.MethodGet, "/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !bytes.Contains([]byte(body), []byte("workergraph_queues_total")) {
		t.Fatalf("expected prometheus metrics, got: %s", body)
	}
	if !bytes.Contains([]byte(body), []byte("workergraph_incidents_total")) {
		t.Fatalf("expected incidents metric, got: %s", body)
	}
}

func TestPushFederationSnapshot(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Register a cluster first
	doJSONRequest(router, http.MethodPost, "/v1/federation/clusters", map[string]string{
		"id": "cluster-snap", "name": "test-cluster", "endpoint": "https://c1.example.com",
	})

	t.Run("valid snapshot", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/federation/snapshots", map[string]interface{}{
			"cluster_id": "cluster-snap",
			"queues":     []interface{}{},
			"timestamp":  time.Now().UTC().Format(time.RFC3339),
		})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("got %d, want 202; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing cluster_id", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/federation/snapshots", map[string]interface{}{
			"queues": []interface{}{},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestFederationHeartbeat(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Register a cluster first
	doJSONRequest(router, http.MethodPost, "/v1/federation/clusters", map[string]string{
		"id": "cluster-hb", "name": "hb-cluster", "endpoint": "https://c2.example.com",
	})

	t.Run("valid heartbeat", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/federation/heartbeat", map[string]string{
			"cluster_id": "cluster-hb",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("unknown cluster", func(t *testing.T) {
		rec := doJSONRequest(router, http.MethodPost, "/v1/federation/heartbeat", map[string]string{
			"cluster_id": "nonexistent",
		})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})
}
