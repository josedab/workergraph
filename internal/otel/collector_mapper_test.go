// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// --- EnvelopeMapper additional tests ---

func TestEnvelopeMapper_ClassifiesByQueueName(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{"queue.name": "orders"}, StartTime: time.Now()},
	})
	if len(envs) != 1 || envs[0].EntityType != "queue" || envs[0].EventType != "queue.observed" {
		t.Errorf("expected queue/queue.observed, got %s/%s", envs[0].EntityType, envs[0].EventType)
	}
}

func TestEnvelopeMapper_ClassifiesJobCompleted(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{"job.id": "j1"}, Status: "ok", StartTime: time.Now()},
	})
	if envs[0].EntityType != "job" || envs[0].EventType != "job.completed" {
		t.Errorf("got %s/%s", envs[0].EntityType, envs[0].EventType)
	}
}

func TestEnvelopeMapper_ClassifiesJobFailed(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{"job.id": "j1"}, Status: "error", StartTime: time.Now()},
	})
	if envs[0].EventType != "job.failed" {
		t.Errorf("expected job.failed, got %s", envs[0].EventType)
	}
}

func TestEnvelopeMapper_ClassifiesWorker(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{"worker.id": "w1"}, StartTime: time.Now()},
	})
	if envs[0].EntityType != "worker" || envs[0].EventType != "worker.heartbeat" {
		t.Errorf("got %s/%s", envs[0].EntityType, envs[0].EventType)
	}
}

func TestEnvelopeMapper_DefaultsToTrace(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{}, StartTime: time.Now()},
	})
	if envs[0].EntityType != "trace" || envs[0].EventType != "trace.span" {
		t.Errorf("got %s/%s", envs[0].EntityType, envs[0].EventType)
	}
}

func TestEnvelopeMapper_NilAttributes(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	envs := m.MapSpansToEnvelopes([]IngestedSpan{
		{TraceID: "t1", SpanID: "s1", Attributes: nil, StartTime: time.Now()},
	})
	if len(envs) != 1 {
		t.Fatalf("expected 1 envelope, got %d", len(envs))
	}
	if envs[0].WorkspaceID != "default" {
		t.Errorf("expected default workspace, got %q", envs[0].WorkspaceID)
	}
}

func TestEnvelopeMapper_DrainClearsBuffer(t *testing.T) {
	t.Parallel()
	m := NewEnvelopeMapper()
	m.MapSpansToEnvelopes([]IngestedSpan{{TraceID: "t1", SpanID: "s1", Attributes: map[string]string{}, StartTime: time.Now()}})

	d1 := m.Drain()
	if len(d1) != 1 {
		t.Errorf("expected 1, got %d", len(d1))
	}
	d2 := m.Drain()
	if len(d2) != 0 {
		t.Errorf("expected 0, got %d", len(d2))
	}
}

// --- OTLPExporter flush + run tests ---

func TestOTLPExporter_FlushEmpty_NoOp(t *testing.T) {
	t.Parallel()
	e := NewOTLPExporter(Config{Enabled: true, Endpoint: "http://localhost:9999"})
	err := e.Flush(context.Background())
	if err != nil {
		t.Errorf("empty flush should not error: %v", err)
	}
}

func TestOTLPExporter_FlushToServer(t *testing.T) {
	t.Parallel()
	var got OTLPBatch
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	e := NewOTLPExporter(Config{Enabled: true, Endpoint: srv.URL, ServiceName: "svc"})
	e.RecordSpan(Span{TraceID: "t", SpanID: "s", Name: "n"})
	e.RecordMetric(MetricPoint{Name: "m", Value: 1.0})

	if err := e.Flush(context.Background()); err != nil {
		t.Fatalf("flush error: %v", err)
	}
	if len(got.Spans) != 1 || len(got.Metrics) != 1 {
		t.Errorf("expected 1 span + 1 metric, got %d + %d", len(got.Spans), len(got.Metrics))
	}
}

func TestOTLPExporter_FlushHTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	e := NewOTLPExporter(Config{Enabled: true, Endpoint: srv.URL})
	e.RecordSpan(Span{TraceID: "t"})
	err := e.Flush(context.Background())
	if err == nil {
		t.Error("expected error for 503")
	}
}

func TestOTLPExporter_RunExitsOnCancel(t *testing.T) {
	t.Parallel()
	e := NewOTLPExporter(Config{Enabled: true})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	cancel()

	select {
	case err := <-done:
		if err != context.Canceled {
			t.Errorf("expected Canceled, got %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run stuck")
	}
}

// --- OTLPReceiver HTTP handler tests ---

func TestOTLPReceiver_HTTPHandler_Valid(t *testing.T) {
	t.Parallel()
	r := NewOTLPReceiver()
	h := r.HTTPHandler()

	body, _ := json.Marshal([]IngestedSpan{{TraceID: "t1", SpanID: "s1"}})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Errorf("expected 202, got %d", rec.Code)
	}
	if r.Pending() != 1 {
		t.Errorf("expected 1 pending, got %d", r.Pending())
	}
}

func TestOTLPReceiver_HTTPHandler_GETRejected(t *testing.T) {
	t.Parallel()
	h := NewOTLPReceiver().HTTPHandler()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

func TestOTLPReceiver_HTTPHandler_BadJSON(t *testing.T) {
	t.Parallel()
	h := NewOTLPReceiver().HTTPHandler()
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte("{bad")))
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

// --- TopologyDiscovery tests ---

func TestTopologyDiscovery_BuildsDAG(t *testing.T) {
	t.Parallel()
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "p", ServiceName: "a", Attributes: map[string]string{}},
		{SpanID: "c", ParentSpanID: "p", ServiceName: "b", Attributes: map[string]string{}},
	}
	edges := td.DiscoverFromSpans(spans)
	if len(edges) != 1 || edges[0].FromService != "a" || edges[0].ToService != "b" {
		t.Errorf("unexpected edges: %+v", edges)
	}
}

func TestTopologyDiscovery_SkipsSameService(t *testing.T) {
	t.Parallel()
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "p", ServiceName: "a", Attributes: map[string]string{}},
		{SpanID: "c", ParentSpanID: "p", ServiceName: "a", Attributes: map[string]string{}},
	}
	if len(td.DiscoverFromSpans(spans)) != 0 {
		t.Error("expected 0 edges for same service")
	}
}

func TestTopologyDiscovery_WeightIncrement(t *testing.T) {
	t.Parallel()
	td := NewTopologyDiscovery()
	for i := 0; i < 3; i++ {
		td.DiscoverFromSpans([]IngestedSpan{
			{SpanID: "p", ServiceName: "x", Attributes: map[string]string{}},
			{SpanID: "c", ParentSpanID: "p", ServiceName: "y", Attributes: map[string]string{}},
		})
	}
	topo := td.GetTopology()
	if len(topo) != 1 || topo[0].Weight != 3.0 {
		t.Errorf("expected weight 3.0, got %+v", topo)
	}
}

// --- CollectorBridge wiring ---

func TestCollectorBridge_DrainEnvelopes(t *testing.T) {
	t.Parallel()
	cb := NewCollectorBridge(Config{Enabled: true})
	cb.Receiver.Ingest(IngestedSpan{TraceID: "t", SpanID: "s", Attributes: map[string]string{}, StartTime: time.Now()})

	drained := cb.Receiver.Drain()
	cb.EnvelopeMapper.MapSpansToEnvelopes(drained)

	envs := cb.DrainEnvelopes()
	if len(envs) != 1 {
		t.Errorf("expected 1 envelope, got %d", len(envs))
	}
}

// --- attrOrDefault ---

func TestAttrOrDefault_Found(t *testing.T) {
	t.Parallel()
	if v := attrOrDefault(map[string]string{"k": "v"}, "k", "d"); v != "v" {
		t.Errorf("expected v, got %q", v)
	}
}

func TestAttrOrDefault_Missing(t *testing.T) {
	t.Parallel()
	if v := attrOrDefault(map[string]string{}, "k", "d"); v != "d" {
		t.Errorf("expected d, got %q", v)
	}
}

func TestAttrOrDefault_EmptyValue(t *testing.T) {
	t.Parallel()
	if v := attrOrDefault(map[string]string{"k": ""}, "k", "d"); v != "d" {
		t.Errorf("expected d for empty, got %q", v)
	}
}
