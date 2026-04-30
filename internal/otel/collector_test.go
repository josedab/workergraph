// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOTLPExporter_RecordAndFlush(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer ts.Close()

	cfg := Config{Enabled: true, Endpoint: ts.URL, ServiceName: "test"}
	exporter := NewOTLPExporter(cfg)

	exporter.RecordSpan(Span{Name: "test.span", StartTime: time.Now(), EndTime: time.Now()})
	exporter.RecordMetric(MetricPoint{Name: "test.metric", Value: 42.0})

	if exporter.PendingSpans() != 1 {
		t.Fatalf("expected 1 pending span, got %d", exporter.PendingSpans())
	}
	if exporter.PendingMetrics() != 1 {
		t.Fatalf("expected 1 pending metric, got %d", exporter.PendingMetrics())
	}

	if err := exporter.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	if exporter.PendingSpans() != 0 {
		t.Fatalf("expected 0 pending spans after flush, got %d", exporter.PendingSpans())
	}
}

func TestOTLPExporter_DisabledNoop(t *testing.T) {
	cfg := Config{Enabled: false}
	exporter := NewOTLPExporter(cfg)

	exporter.RecordSpan(Span{Name: "test"})
	exporter.RecordMetric(MetricPoint{Name: "test"})

	if exporter.PendingSpans() != 0 {
		t.Fatal("disabled exporter should not buffer spans")
	}
}

func TestOTLPReceiver_IngestAndDrain(t *testing.T) {
	receiver := NewOTLPReceiver()

	receiver.Ingest(IngestedSpan{SpanID: "s1", ServiceName: "svc-a"})
	receiver.IngestBatch([]IngestedSpan{
		{SpanID: "s2", ServiceName: "svc-b"},
		{SpanID: "s3", ServiceName: "svc-c"},
	})

	if receiver.Pending() != 3 {
		t.Fatalf("expected 3 pending, got %d", receiver.Pending())
	}

	drained := receiver.Drain()
	if len(drained) != 3 {
		t.Fatalf("expected 3 drained, got %d", len(drained))
	}
	if receiver.Pending() != 0 {
		t.Fatal("expected 0 pending after drain")
	}
}

func TestTopologyDiscovery_DiscoverFromSpans(t *testing.T) {
	td := NewTopologyDiscovery()

	spans := []IngestedSpan{
		{SpanID: "root", ServiceName: "order-service", OperationName: "process_order"},
		{SpanID: "child", ParentSpanID: "root", ServiceName: "payment-service", OperationName: "charge"},
	}

	discovered := td.DiscoverFromSpans(spans)
	if len(discovered) != 1 {
		t.Fatalf("expected 1 edge, got %d", len(discovered))
	}
	if discovered[0].FromService != "order-service" || discovered[0].ToService != "payment-service" {
		t.Fatalf("unexpected edge: %+v", discovered[0])
	}

	topology := td.GetTopology()
	if len(topology) != 1 {
		t.Fatalf("expected 1 topology edge, got %d", len(topology))
	}
}

func TestTopologyDiscovery_SameServiceSkipped(t *testing.T) {
	td := NewTopologyDiscovery()

	spans := []IngestedSpan{
		{SpanID: "root", ServiceName: "svc-a"},
		{SpanID: "child", ParentSpanID: "root", ServiceName: "svc-a"},
	}

	discovered := td.DiscoverFromSpans(spans)
	if len(discovered) != 0 {
		t.Fatal("same-service edges should be skipped")
	}
}

func TestCollectorBridge_Creation(t *testing.T) {
	cfg := Config{Enabled: true, Endpoint: "localhost:4317", ServiceName: "test"}
	bridge := NewCollectorBridge(cfg)

	if bridge.Exporter == nil || bridge.Receiver == nil || bridge.Topology == nil {
		t.Fatal("bridge components should not be nil")
	}
}

func TestOTLPExporter_RecordQueueMetrics(t *testing.T) {
	cfg := Config{Enabled: true, ServiceName: "test"}
	exporter := NewOTLPExporter(cfg)

	exporter.RecordQueueMetrics("queue-1", 100, 0.15, 0.75)

	if exporter.PendingMetrics() != 3 {
		t.Fatalf("expected 3 queue metrics, got %d", exporter.PendingMetrics())
	}
}
