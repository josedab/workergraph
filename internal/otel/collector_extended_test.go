// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOTLPReceiver_IngestSetsTimestamp(t *testing.T) {
	r := NewOTLPReceiver()
	r.Ingest(IngestedSpan{SpanID: "s1"})
	drained := r.Drain()
	if drained[0].IngestedAt.IsZero() {
		t.Fatal("expected IngestedAt to be set")
	}
}

func TestOTLPReceiver_IngestPreservesTimestamp(t *testing.T) {
	r := NewOTLPReceiver()
	ts := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	r.Ingest(IngestedSpan{SpanID: "s1", IngestedAt: ts})
	drained := r.Drain()
	if !drained[0].IngestedAt.Equal(ts) {
		t.Fatalf("expected preserved timestamp, got %s", drained[0].IngestedAt)
	}
}

func TestOTLPReceiver_IngestBatchSetsTimestamp(t *testing.T) {
	r := NewOTLPReceiver()
	r.IngestBatch([]IngestedSpan{{SpanID: "s1"}, {SpanID: "s2"}})
	drained := r.Drain()
	for _, s := range drained {
		if s.IngestedAt.IsZero() {
			t.Fatal("expected IngestedAt to be set for batch items")
		}
	}
}

func TestOTLPReceiver_DrainClearsBuffer(t *testing.T) {
	r := NewOTLPReceiver()
	r.Ingest(IngestedSpan{SpanID: "s1"})
	r.Drain()
	if r.Pending() != 0 {
		t.Fatal("expected 0 pending after drain")
	}
}

func TestOTLPReceiver_HTTPHandler_ValidPost(t *testing.T) {
	r := NewOTLPReceiver()
	handler := r.HTTPHandler()

	body := `[{"span_id":"s1","service_name":"svc-a"},{"span_id":"s2","service_name":"svc-b"}]`
	req := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
	var resp map[string]int
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["accepted"] != 2 {
		t.Fatalf("expected 2, got %d", resp["accepted"])
	}
	if r.Pending() != 2 {
		t.Fatalf("expected 2 pending, got %d", r.Pending())
	}
}

func TestOTLPReceiver_HTTPHandler_InvalidJSON(t *testing.T) {
	r := NewOTLPReceiver()
	handler := r.HTTPHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader("{bad"))
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestOTLPReceiver_HTTPHandler_GetNotAllowed(t *testing.T) {
	r := NewOTLPReceiver()
	handler := r.HTTPHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/traces", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestOTLPExporter_RecordJobLifecycleSpan(t *testing.T) {
	cfg := Config{Enabled: true, ServiceName: "test"}
	e := NewOTLPExporter(cfg)

	now := time.Now()
	e.RecordJobLifecycleSpan("job-1", "queue-1", "completed", now.Add(-time.Second), now)

	if e.PendingSpans() != 1 {
		t.Fatalf("expected 1 span, got %d", e.PendingSpans())
	}
}

func TestTopologyDiscovery_ParentChildEdges(t *testing.T) {
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "root", ServiceName: "api"},
		{SpanID: "child1", ParentSpanID: "root", ServiceName: "payment"},
		{SpanID: "child2", ParentSpanID: "root", ServiceName: "shipping"},
	}

	discovered := td.DiscoverFromSpans(spans)
	if len(discovered) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(discovered))
	}
}

func TestTopologyDiscovery_DuplicateEdgeWeight(t *testing.T) {
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "r1", ServiceName: "api"},
		{SpanID: "c1", ParentSpanID: "r1", ServiceName: "payment"},
	}
	td.DiscoverFromSpans(spans)

	// Same edge again
	spans2 := []IngestedSpan{
		{SpanID: "r2", ServiceName: "api"},
		{SpanID: "c2", ParentSpanID: "r2", ServiceName: "payment"},
	}
	td.DiscoverFromSpans(spans2)

	edges := td.GetTopology()
	if len(edges) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(edges))
	}
	if edges[0].Weight != 2.0 {
		t.Fatalf("expected weight 2.0, got %f", edges[0].Weight)
	}
}

func TestTopologyDiscovery_QueueNameAttribute(t *testing.T) {
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "root", ServiceName: "producer", Attributes: map[string]string{"queue.name": "ingest-queue"}},
		{SpanID: "child", ParentSpanID: "root", ServiceName: "consumer", Attributes: map[string]string{"queue.name": "process-queue"}},
	}
	discovered := td.DiscoverFromSpans(spans)
	if len(discovered) != 1 {
		t.Fatalf("expected 1 edge with queue.name override, got %d", len(discovered))
	}
	if discovered[0].FromService != "ingest-queue" || discovered[0].ToService != "process-queue" {
		t.Fatalf("unexpected edge: %+v", discovered[0])
	}
}

func TestTopologyDiscovery_NoParent(t *testing.T) {
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "orphan", ServiceName: "svc-a"},
	}
	discovered := td.DiscoverFromSpans(spans)
	if len(discovered) != 0 {
		t.Fatal("expected 0 edges for orphan span")
	}
}

func TestTopologyDiscovery_EmptySpans(t *testing.T) {
	td := NewTopologyDiscovery()
	discovered := td.DiscoverFromSpans(nil)
	if len(discovered) != 0 {
		t.Fatal("expected 0 edges")
	}
}

func TestTopologyDiscovery_GetTopology_Concurrent(t *testing.T) {
	td := NewTopologyDiscovery()
	spans := []IngestedSpan{
		{SpanID: "r", ServiceName: "a"},
		{SpanID: "c", ParentSpanID: "r", ServiceName: "b"},
	}
	td.DiscoverFromSpans(spans)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			edges := td.GetTopology()
			if len(edges) == 0 {
				t.Error("expected edges")
			}
		}()
	}
	wg.Wait()
}

func TestOTLPExporter_RecordMetric(t *testing.T) {
	e := NewOTLPExporter(Config{Enabled: true})
	e.RecordMetric(MetricPoint{Name: "m1", Value: 1.0})
	e.RecordMetric(MetricPoint{Name: "m2", Value: 2.0})
	if e.PendingMetrics() != 2 {
		t.Fatalf("expected 2 metrics, got %d", e.PendingMetrics())
	}
}

func TestOTLPExporter_RecordSpan(t *testing.T) {
	e := NewOTLPExporter(Config{Enabled: true})
	e.RecordSpan(Span{Name: "s1"})
	if e.PendingSpans() != 1 {
		t.Fatalf("expected 1 span, got %d", e.PendingSpans())
	}
}
