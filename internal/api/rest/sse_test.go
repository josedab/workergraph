// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestMatchesFilter(t *testing.T) {
	base := domain.Envelope{
		EventID:    "evt-1",
		EntityType: "queue",
		EntityID:   "q-1",
		EventType:  "status_changed",
		Normalized: domain.NormalizedData{QueueID: "q-1"},
		SourceMetadata: map[string]interface{}{
			"severity": "sev1",
		},
	}

	tests := []struct {
		name       string
		entityType string
		queueID    string
		severity   string
		want       bool
	}{
		{name: "no filters match all", entityType: "", queueID: "", severity: "", want: true},
		{name: "entity_type match", entityType: "queue", queueID: "", severity: "", want: true},
		{name: "entity_type mismatch", entityType: "worker", queueID: "", severity: "", want: false},
		{name: "queue_id match via normalized", entityType: "", queueID: "q-1", severity: "", want: true},
		{name: "queue_id mismatch", entityType: "", queueID: "q-999", severity: "", want: false},
		{name: "severity match", entityType: "", queueID: "", severity: "sev1", want: true},
		{name: "severity mismatch", entityType: "", queueID: "", severity: "sev2", want: false},
		{name: "combined match", entityType: "queue", queueID: "q-1", severity: "sev1", want: true},
		{name: "combined partial mismatch", entityType: "queue", queueID: "q-1", severity: "sev3", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := matchesFilter(base, tt.entityType, tt.queueID, tt.severity)
			if got != tt.want {
				t.Fatalf("matchesFilter() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSSEHandlerHeaders(t *testing.T) {
	eb := bus.New(10)
	handler := NewSSEHandler(eb, false)

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, "/v1/stream", nil).WithContext(ctx)
	rr := httptest.NewRecorder()

	fn := &flushNotifier{ResponseRecorder: rr, flushed: make(chan struct{})}

	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(fn, req)
		close(done)
	}()

	// Wait for handler to flush the connected event
	select {
	case <-fn.flushed:
	case <-time.After(30 * time.Second):
		t.Fatal("handler did not flush")
	}

	eb.Publish(domain.Envelope{
		EventID:    "evt-1",
		EntityType: "queue",
		EntityID:   "q-1",
		EventType:  "test",
		OccurredAt: time.Now(),
	})
	cancel()

	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("handler did not finish")
	}

	if ct := rr.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("expected Content-Type 'text/event-stream', got %q", ct)
	}
	if cc := rr.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("expected Cache-Control 'no-cache', got %q", cc)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "event: connected") {
		t.Fatalf("expected 'connected' event in body, got %q", body)
	}
}

// flushNotifier wraps a ResponseRecorder and signals on first Flush.
type flushNotifier struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
	once    sync.Once
}

func (f *flushNotifier) Flush() {
	f.ResponseRecorder.Flush()
	f.once.Do(func() { close(f.flushed) })
}

// nonFlushWriter does not implement http.Flusher
type nonFlushWriter struct {
	code int
	body []byte
}

func (w *nonFlushWriter) Header() http.Header         { return http.Header{} }
func (w *nonFlushWriter) Write(b []byte) (int, error)  { w.body = append(w.body, b...); return len(b), nil }
func (w *nonFlushWriter) WriteHeader(statusCode int)   { w.code = statusCode }

func TestSSEHandlerNonFlushable(t *testing.T) {
	eb := bus.New(10)
	handler := NewSSEHandler(eb, false)

	req := httptest.NewRequest(http.MethodGet, "/v1/stream", nil)
	w := &nonFlushWriter{}

	handler.ServeHTTP(w, req)
	if w.code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for non-flushable writer, got %d", w.code)
	}
}
