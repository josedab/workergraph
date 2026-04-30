// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graphql

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestQueryExceedsDepth(t *testing.T) {
	tests := []struct {
		name string
		query string
		max  int
		want bool
	}{
		{
			name: "exceeds depth",
			query: `{ a { b { c { d { e { f { g { h { i { j { k } } } } } } } } } } }`,
			max:  10,
			want: true,
		},
		{
			name: "exactly at max depth",
			query: `{ a { b { c { d { e { f { g { h { i { j } } } } } } } } } }`,
			max:  10,
			want: false,
		},
		{
			name: "below max depth",
			query: `{ a { b { c } } }`,
			max:  10,
			want: false,
		},
		{
			name: "braces inside string literal ignored",
			query: `{ a(filter: "{ nested { deeply } }") { b } }`,
			max:  3,
			want: false,
		},
		{
			name: "escaped quotes inside strings",
			query: `{ a(filter: "value with \" escaped { brace }") { b } }`,
			max:  3,
			want: false,
		},
		{
			name: "empty query",
			query: "",
			max:  10,
			want: false,
		},
		{
			name: "flat query",
			query: `{ queue(id:"q-1") }`,
			max:  1,
			want: false,
		},
		{
			name: "deeply nested exceeds",
			query: `{ a { b { c } } }`,
			max:  2,
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body, _ := json.Marshal(map[string]string{"query": tt.query})
			got := queryExceedsDepth(body, tt.max)
			if got != tt.want {
				t.Errorf("queryExceedsDepth(%q, %d) = %v, want %v", tt.query, tt.max, got, tt.want)
			}
		})
	}
}

func TestQueryExceedsDepth_InvalidJSON(t *testing.T) {
	got := queryExceedsDepth([]byte("not json"), 10)
	if got {
		t.Error("expected false for invalid JSON")
	}
}

func TestQueryExceedsDepth_MissingQueryField(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"other": "value"})
	got := queryExceedsDepth(body, 10)
	if got {
		t.Error("expected false for missing query field")
	}
}

func TestHandler_RequestBodyLimit(t *testing.T) {
	server := NewServer(
		&queueStoreStub{}, &jobStoreStub{}, &attemptStoreStub{},
		&workerStoreStub{}, &workerPoolStoreStub{},
		&incidentStoreStub{}, &policyStoreStub{}, &ownerStoreStub{},
	)
	handler := server.Handler()

	// Create a body larger than 1MB
	largeBody := strings.Repeat("a", 1<<20+1)
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(largeBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_QueryDepthRejection(t *testing.T) {
	server := NewServer(
		&queueStoreStub{}, &jobStoreStub{}, &attemptStoreStub{},
		&workerStoreStub{}, &workerPoolStoreStub{},
		&incidentStoreStub{}, &policyStoreStub{}, &ownerStoreStub{},
	)
	handler := server.Handler()

	// Build a query with depth > maxQueryDepth (10)
	deepQuery := "{ a"
	for i := 0; i < 12; i++ {
		deepQuery += " { b"
	}
	for i := 0; i < 12; i++ {
		deepQuery += " }"
	}
	deepQuery += " }"

	body, _ := json.Marshal(map[string]string{"query": deepQuery})
	req := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for deep query, got %d; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "maximum depth") {
		t.Fatalf("expected depth error message, got %s", rec.Body.String())
	}
}

func TestWorkerPoolResolver_TechnologyEnvironmentFiltering(t *testing.T) {
	queueStore := &queueStoreStub{
		get: domain.Queue{
			ID:          "queue-1",
			Name:        "payments",
			Technology:  domain.TechnologyCelery,
			Environment: "prod",
		},
	}
	workerStore := &workerStoreStub{
		listFn: func(filters domain.WorkerFilters) []domain.Worker {
			return []domain.Worker{{
				ID:         "worker-1",
				PoolID:     filters.PoolID,
				Technology: domain.TechnologyCelery,
				Status:     domain.WorkerStatusBusy,
			}}
		},
	}
	poolStore := &workerPoolStoreStub{
		list: []domain.WorkerPool{
			{ID: "pool-celery-prod", Technology: domain.TechnologyCelery, Environment: "prod"},
			{ID: "pool-celery-staging", Technology: domain.TechnologyCelery, Environment: "staging"},
			{ID: "pool-sidekiq-prod", Technology: domain.TechnologySidekiq, Environment: "prod"},
		},
	}

	server := NewServer(queueStore, &jobStoreStub{}, &attemptStoreStub{}, workerStore, poolStore, &incidentStoreStub{}, &policyStoreStub{}, &ownerStoreStub{})
	response := executeQuery(t, server, `{ queue(id:"queue-1") { id workers { id poolID } } }`)

	if len(response.Errors) != 0 {
		t.Fatalf("unexpected graphql errors: %+v", response.Errors)
	}

	// Only pool-celery-prod should match (same technology + environment)
	if workerStore.batchCalls != 1 {
		t.Fatalf("expected 1 batch call, got %d", workerStore.batchCalls)
	}
	if len(workerStore.batchPoolIDs) != 1 || workerStore.batchPoolIDs[0] != "pool-celery-prod" {
		t.Fatalf("expected only pool-celery-prod, got %v", workerStore.batchPoolIDs)
	}
}
