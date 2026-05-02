// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newCorrelationTestHandler(t *testing.T) (*rest.Handler, *memory.Store) {
	t.Helper()
	store := memory.NewStore()
	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), nil, nil, nil, nil,
	)
	return handler, store
}

func withChiURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestGetIncidentCorrelationGraph_ValidID(t *testing.T) {
	t.Parallel()
	handler, store := newCorrelationTestHandler(t)

	_ = store.UpsertIncident(context.Background(), domain.Incident{
		ID:          "inc-1",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentTypeRetryStorm,
		Status:      domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/incidents/inc-1/correlation-graph", nil)
	req = withChiURLParam(req, "incident_id", "inc-1")
	rec := httptest.NewRecorder()

	handler.GetIncidentCorrelationGraph(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if resp["data"] == nil {
		t.Error("expected data field in response")
	}
}

func TestGetIncidentCorrelationGraph_MissingID(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/incidents//correlation-graph", nil)
	req = withChiURLParam(req, "incident_id", "")
	rec := httptest.NewRecorder()

	handler.GetIncidentCorrelationGraph(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestGetIncidentCorrelationGraph_NonExistentIncident(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/incidents/nonexistent/correlation-graph", nil)
	req = withChiURLParam(req, "incident_id", "nonexistent")
	rec := httptest.NewRecorder()

	handler.GetIncidentCorrelationGraph(rec, req)

	// The correlation engine returns results even for non-existent incidents (empty correlations)
	// but the exact behavior depends on implementation - either 200 with empty data or 404
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		t.Errorf("expected 200 or 404, got %d", rec.Code)
	}
}

func TestQueryCorrelations_DefaultParams(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if resp["data"] == nil {
		t.Error("expected data field")
	}
	if resp["meta"] == nil {
		t.Error("expected meta field")
	}
}

func TestQueryCorrelations_WithMinStrength(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query?min_strength=0.7", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestQueryCorrelations_WithMaxResults(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query?max_results=10", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestQueryCorrelations_WithWindowDuration(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query?window=1h", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestQueryCorrelations_WithIncidentID(t *testing.T) {
	t.Parallel()
	handler, store := newCorrelationTestHandler(t)

	_ = store.UpsertIncident(context.Background(), domain.Incident{
		ID: "inc-query", Status: domain.IncidentStatusActive, FirstSeenAt: time.Now(),
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query?incident_id=inc-query", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestQueryCorrelations_ResponseFormat(t *testing.T) {
	t.Parallel()
	handler, _ := newCorrelationTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/v1/correlations/query", nil)
	rec := httptest.NewRecorder()

	handler.QueryCorrelations(rec, req)

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	meta, ok := resp["meta"].(map[string]interface{})
	if !ok {
		t.Fatal("expected meta map")
	}
	if meta["count"] == nil {
		t.Error("meta should include count")
	}
	if meta["generated_at"] == nil {
		t.Error("meta should include generated_at")
	}
}
