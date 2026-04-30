// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package generic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestServeHTTP(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		ct         string
		wantStatus int
	}{
		{
			name:       "healthz returns 200",
			method:     http.MethodGet,
			path:       "/healthz",
			wantStatus: http.StatusOK,
		},
		{
			name:       "ingest single envelope",
			method:     http.MethodPost,
			path:       "/ingest",
			body:       `{"event_type":"queue.snapshot","entity_type":"queue","entity_id":"q1"}`,
			ct:         "application/json",
			wantStatus: http.StatusOK,
		},
		{
			name:       "ingest batch envelopes",
			method:     http.MethodPost,
			path:       "/ingest",
			body:       `[{"event_type":"queue.snapshot","entity_id":"q1"},{"event_type":"queue.snapshot","entity_id":"q2"}]`,
			ct:         "application/json",
			wantStatus: http.StatusOK,
		},
		{
			name:       "method not allowed on GET ingest",
			method:     http.MethodGet,
			path:       "/ingest",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "missing content type",
			method:     http.MethodPost,
			path:       "/ingest",
			body:       `{"event_type":"test"}`,
			ct:         "",
			wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:       "empty body",
			method:     http.MethodPost,
			path:       "/ingest",
			body:       "",
			ct:         "application/json",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid JSON",
			method:     http.MethodPost,
			path:       "/ingest",
			body:       `{invalid`,
			ct:         "application/json",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			adapter := New(Config{WorkspaceID: "test-ws"})
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.ct != "" {
				req.Header.Set("Content-Type", tt.ct)
			}
			rec := httptest.NewRecorder()
			adapter.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got status %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestHealthCheck(t *testing.T) {
	adapter := New(Config{ListenAddr: ":9090", WorkspaceID: "ws-health"})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	adapter.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if healthy, ok := resp["healthy"].(bool); !ok || !healthy {
		t.Fatalf("expected healthy=true, got %v", resp["healthy"])
	}
}

func TestIngestStoresEnvelopes(t *testing.T) {
	adapter := New(Config{WorkspaceID: "ws-test"})

	body := `{"event_type":"queue.snapshot","entity_type":"queue","entity_id":"q-1"}`
	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	adapter.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid response: %v", err)
	}
	if accepted, ok := result["accepted"].(float64); !ok || accepted != 1 {
		t.Fatalf("expected accepted=1, got %v", result["accepted"])
	}

	envelopes, err := adapter.Poll(req.Context(), time.Time{})
	if err != nil {
		t.Fatalf("poll error: %v", err)
	}
	if len(envelopes) != 1 {
		t.Fatalf("expected 1 envelope, got %d", len(envelopes))
	}
	if envelopes[0].WorkspaceID != "ws-test" {
		t.Fatalf("expected workspace ws-test, got %s", envelopes[0].WorkspaceID)
	}
}

func TestEnvelopeValidation(t *testing.T) {
	adapter := New(Config{WorkspaceID: "ws-val"})

	envelope := domain.Envelope{
		EventType:  "queue.snapshot",
		EntityType: "queue",
		EntityID:   "q-1",
	}
	adapter.Ingest(envelope)

	ctx := context.Background()
	envelopes, err := adapter.Poll(ctx, time.Time{})
	if err != nil {
		t.Fatalf("poll error: %v", err)
	}
	if len(envelopes) != 1 {
		t.Fatalf("expected 1, got %d", len(envelopes))
	}
	e := envelopes[0]
	if e.EventID == "" {
		t.Error("expected EventID to be auto-generated")
	}
	if e.WorkspaceID != "ws-val" {
		t.Errorf("expected workspace ws-val, got %s", e.WorkspaceID)
	}
	if e.OccurredAt.IsZero() {
		t.Error("expected OccurredAt to be set")
	}
	if e.Source.Technology != domain.TechnologyGeneric {
		t.Errorf("expected technology generic, got %s", e.Source.Technology)
	}
}
