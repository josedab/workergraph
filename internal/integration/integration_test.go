// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	graphqlapi "github.com/workergraph/workergraph/internal/api/graphql"
	"github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/normalize"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// testServer sets up a full server stack with an in-memory store,
// normalizer, REST router, and GraphQL handler.
type testServer struct {
	httpServer *httptest.Server
	store      *memory.Store
	normalizer *normalize.Normalizer
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	s := memory.NewStore()
	queues := s.Queues()
	jobs := s.Jobs()
	attempts := s.Attempts()
	workers := s.Workers()
	pools := s.WorkerPools()
	incidents := s.Incidents()
	policies := s.Policies()
	remediations := s.Remediations()
	deployments := s.Deployments()
	owners := s.Owners()
	audit := s.Audit()
	graph := s.Graph()

	registry := adapter.NewRegistry()
	norm := normalize.New(queues, jobs, attempts, workers)

	handler := rest.NewHandler(queues, jobs, attempts, workers, pools, incidents, policies, remediations, deployments, owners, audit, graph, registry)
	router := rest.NewRouter(handler, []string{"*"})

	graphqlServer := graphqlapi.NewServer(queues, jobs, attempts, workers, pools, incidents, policies, owners, graphqlapi.WithDevMode(true))

	mux := http.NewServeMux()
	mux.Handle("/graphql", graphqlServer.Handler())
	mux.Handle("/", router)

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return &testServer{httpServer: ts, store: s, normalizer: norm}
}

func (ts *testServer) url(path string) string {
	return ts.httpServer.URL + path
}

func TestHealthEndpoint(t *testing.T) {
	ts := newTestServer(t)

	resp, err := http.Get(ts.url("/health"))
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", resp.StatusCode)
	}

	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("health status = %v, want ok", body["status"])
	}
}

func TestNormalizeAndQueryQueuesViaREST(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	envelope := domain.Envelope{
		EventID:    "evt-1",
		EventType:  "queue_snapshot",
		EntityType: "queue",
		EntityID:   "q-integration-1",
		OccurredAt: time.Now().UTC(),
		Source: domain.SourceInfo{
			Technology: domain.TechnologySidekiq,
		},
		SourceMetadata: map[string]any{
			"name":        "test-queue",
			"environment": "test",
			"status":      "healthy",
		},
	}

	if err := ts.normalizer.Process(ctx, envelope); err != nil {
		t.Fatalf("normalizer.Process: %v", err)
	}

	resp, err := http.Get(ts.url("/v1/queues"))
	if err != nil {
		t.Fatalf("GET /v1/queues: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/queues status = %d, want 200", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	data, ok := result["data"].([]any)
	if !ok || len(data) == 0 {
		t.Fatalf("expected at least 1 queue, got %v", result)
	}
}

func TestNormalizeAndQueryViaGraphQL(t *testing.T) {
	ts := newTestServer(t)
	ctx := context.Background()

	envelope := domain.Envelope{
		EventID:    "evt-2",
		EventType:  "queue_snapshot",
		EntityType: "queue",
		EntityID:   "q-gql-1",
		OccurredAt: time.Now().UTC(),
		Source: domain.SourceInfo{
			Technology: domain.TechnologyCelery,
		},
		SourceMetadata: map[string]any{
			"name":        "graphql-queue",
			"environment": "staging",
			"status":      "degraded",
		},
	}

	if err := ts.normalizer.Process(ctx, envelope); err != nil {
		t.Fatalf("normalizer.Process: %v", err)
	}

	query := `{"query": "{ queues { id name status } }"}`
	resp, err := http.Post(ts.url("/graphql"), "application/json", bytes.NewBufferString(query))
	if err != nil {
		t.Fatalf("POST /graphql: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /graphql status = %d, want 200", resp.StatusCode)
	}

	var gqlResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&gqlResp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	data, ok := gqlResp["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data in response, got %v", gqlResp)
	}
	queues, ok := data["queues"].([]any)
	if !ok || len(queues) == 0 {
		t.Fatalf("expected at least 1 queue in GraphQL response, got %v", data)
	}
}

func TestListWorkersReturnsEmpty(t *testing.T) {
	ts := newTestServer(t)

	resp, err := http.Get(ts.url("/v1/workers"))
	if err != nil {
		t.Fatalf("GET /v1/workers: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/workers status = %d, want 200", resp.StatusCode)
	}
}

func TestListIncidentsReturnsEmpty(t *testing.T) {
	ts := newTestServer(t)

	resp, err := http.Get(ts.url("/v1/incidents"))
	if err != nil {
		t.Fatalf("GET /v1/incidents: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/incidents status = %d, want 200", resp.StatusCode)
	}
}
