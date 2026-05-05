// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/otel"
)

// --- OTLPReceiver Ingest/Drain tests ---

func TestReceiver_IngestAndDrain(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	assert.Equal(t, 0, r.Pending())

	r.Ingest(otel.IngestedSpan{TraceID: "t1", SpanID: "s1", ServiceName: "svc-a"})
	r.Ingest(otel.IngestedSpan{TraceID: "t1", SpanID: "s2", ServiceName: "svc-b"})
	assert.Equal(t, 2, r.Pending())

	spans := r.Drain()
	assert.Len(t, spans, 2)
	assert.Equal(t, 0, r.Pending())
	assert.Equal(t, "t1", spans[0].TraceID)
}

func TestReceiver_IngestBatch(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()

	batch := []otel.IngestedSpan{
		{TraceID: "t1", SpanID: "s1"},
		{TraceID: "t1", SpanID: "s2"},
		{TraceID: "t2", SpanID: "s3"},
	}
	r.IngestBatch(batch)
	assert.Equal(t, 3, r.Pending())

	drained := r.Drain()
	assert.Len(t, drained, 3)
	for _, s := range drained {
		assert.False(t, s.IngestedAt.IsZero(), "IngestedAt should be set")
	}
}

func TestReceiver_DrainReturnsAll(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()

	for i := 0; i < 100; i++ {
		r.Ingest(otel.IngestedSpan{SpanID: "s"})
	}

	spans := r.Drain()
	assert.Len(t, spans, 100)
	assert.Equal(t, 0, r.Pending())

	// Second drain returns empty
	assert.Empty(t, r.Drain())
}

// --- HTTPHandler tests ---

func TestHTTPHandler_RejectsNonPOST(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	handler := r.HTTPHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/traces", nil)
	rr := httptest.NewRecorder()
	handler(rr, req)
	assert.Equal(t, http.StatusMethodNotAllowed, rr.Code)
}

func TestHTTPHandler_MalformedJSON(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	handler := r.HTTPHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader("not json"))
	rr := httptest.NewRecorder()
	handler(rr, req)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHTTPHandler_ValidPayload(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	handler := r.HTTPHandler()

	spans := []otel.IngestedSpan{
		{TraceID: "t1", SpanID: "s1", ServiceName: "api"},
		{TraceID: "t1", SpanID: "s2", ServiceName: "worker"},
	}
	body, _ := json.Marshal(spans)
	req := httptest.NewRequest(http.MethodPost, "/v1/traces", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	handler(rr, req)

	assert.Equal(t, http.StatusAccepted, rr.Code)
	assert.Equal(t, 2, r.Pending())
}

func TestHTTPHandler_OversizedPayload(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	handler := r.HTTPHandler()

	// Create payload larger than 10MB
	huge := strings.Repeat("x", 11<<20)
	req := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader(huge))
	rr := httptest.NewRecorder()
	handler(rr, req)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// --- TopologyDiscovery tests ---

func TestTopologyDiscovery_BuildsEdges(t *testing.T) {
	t.Parallel()
	td := otel.NewTopologyDiscovery()

	spans := []otel.IngestedSpan{
		{SpanID: "s1", ServiceName: "api-gateway", Attributes: map[string]string{}},
		{SpanID: "s2", ParentSpanID: "s1", ServiceName: "order-service", Attributes: map[string]string{}},
		{SpanID: "s3", ParentSpanID: "s2", ServiceName: "payment-service", Attributes: map[string]string{}},
	}

	edges := td.DiscoverFromSpans(spans)
	assert.Len(t, edges, 2)

	all := td.GetTopology()
	assert.Len(t, all, 2)
}

func TestTopologyDiscovery_DeduplicatesEdges(t *testing.T) {
	t.Parallel()
	td := otel.NewTopologyDiscovery()

	spans := []otel.IngestedSpan{
		{SpanID: "s1", ServiceName: "svc-a", Attributes: map[string]string{}},
		{SpanID: "s2", ParentSpanID: "s1", ServiceName: "svc-b", Attributes: map[string]string{}},
	}

	td.DiscoverFromSpans(spans)
	td.DiscoverFromSpans(spans) // duplicate

	all := td.GetTopology()
	assert.Len(t, all, 1)
	assert.Equal(t, 2.0, all[0].Weight) // weight incremented
}

func TestTopologyDiscovery_SkipsSameService(t *testing.T) {
	t.Parallel()
	td := otel.NewTopologyDiscovery()

	spans := []otel.IngestedSpan{
		{SpanID: "s1", ServiceName: "svc-a", Attributes: map[string]string{}},
		{SpanID: "s2", ParentSpanID: "s1", ServiceName: "svc-a", Attributes: map[string]string{}},
	}

	edges := td.DiscoverFromSpans(spans)
	assert.Empty(t, edges)
}

func TestTopologyDiscovery_UsesQueueNameAttribute(t *testing.T) {
	t.Parallel()
	td := otel.NewTopologyDiscovery()

	spans := []otel.IngestedSpan{
		{SpanID: "s1", ServiceName: "producer", Attributes: map[string]string{"queue.name": "orders"}},
		{SpanID: "s2", ParentSpanID: "s1", ServiceName: "consumer", Attributes: map[string]string{"queue.name": "payments"}},
	}

	edges := td.DiscoverFromSpans(spans)
	assert.Len(t, edges, 1)
	assert.Equal(t, "orders", edges[0].FromService)
	assert.Equal(t, "payments", edges[0].ToService)
}

// --- EnvelopeMapper tests ---

func TestEnvelopeMapper_QueueSpan(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	spans := []otel.IngestedSpan{{
		TraceID:     "t1",
		SpanID:      "s1",
		ServiceName: "worker-svc",
		StartTime:   time.Now(),
		Attributes:  map[string]string{"queue.name": "orders"},
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "queue", envelopes[0].EntityType)
	assert.Equal(t, "orders", envelopes[0].EntityID)
	assert.Equal(t, "queue.observed", envelopes[0].EventType)
}

func TestEnvelopeMapper_JobSpan(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	spans := []otel.IngestedSpan{{
		TraceID:     "t1",
		SpanID:      "s1",
		ServiceName: "worker",
		Attributes:  map[string]string{"job.id": "j-123"},
		Status:      "ok",
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "job", envelopes[0].EntityType)
	assert.Equal(t, "j-123", envelopes[0].EntityID)
	assert.Equal(t, "job.completed", envelopes[0].EventType)
}

func TestEnvelopeMapper_JobErrorSpan(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	spans := []otel.IngestedSpan{{
		TraceID:    "t1",
		SpanID:     "s1",
		Attributes: map[string]string{"job.id": "j-err"},
		Status:     "error",
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "job.failed", envelopes[0].EventType)
}

func TestEnvelopeMapper_WorkerSpan(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	spans := []otel.IngestedSpan{{
		TraceID:    "t1",
		SpanID:     "s1",
		Attributes: map[string]string{"worker.id": "w-1"},
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "worker", envelopes[0].EntityType)
	assert.Equal(t, "worker.heartbeat", envelopes[0].EventType)
}

func TestEnvelopeMapper_DefaultWorkspaceID(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	// No workspace.id attribute → should default to "default"
	spans := []otel.IngestedSpan{{
		TraceID:    "t1",
		SpanID:     "s1",
		Attributes: map[string]string{},
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "default", envelopes[0].WorkspaceID)
}

func TestEnvelopeMapper_ExplicitWorkspaceID(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	spans := []otel.IngestedSpan{{
		TraceID:    "t1",
		SpanID:     "s1",
		Attributes: map[string]string{"workspace.id": "ws-tenant-1"},
	}}

	envelopes := mapper.MapSpansToEnvelopes(spans)
	require.Len(t, envelopes, 1)
	assert.Equal(t, "ws-tenant-1", envelopes[0].WorkspaceID)
}

func TestEnvelopeMapper_DrainClearsBuffer(t *testing.T) {
	t.Parallel()
	mapper := otel.NewEnvelopeMapper()

	mapper.MapSpansToEnvelopes([]otel.IngestedSpan{{SpanID: "s1", Attributes: map[string]string{}}})
	assert.Len(t, mapper.Drain(), 1)
	assert.Empty(t, mapper.Drain())
}

// --- OTLPProtobufReceiver tests ---

func TestProtobufReceiver_HandleTraces(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	pr := otel.NewOTLPProtobufReceiver(r)
	handler := pr.Handler()

	payload := otel.OTLPTracesPayload{
		ResourceSpans: []otel.ResourceSpan{{
			Resource: otel.OTLPResource{
				Attributes: []otel.OTLPAttribute{{Key: "service.name", Value: otel.OTLPAttrValue{StringValue: "my-svc"}}},
			},
			ScopeSpans: []otel.ScopeSpan{{
				Spans: []otel.OTLPSpan{{
					TraceID: "abc", SpanID: "def", Name: "process",
				}},
			}},
		}},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/v1/traces", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, 1, r.Pending())
}

func TestProtobufReceiver_HandleTracesDecodeError(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	pr := otel.NewOTLPProtobufReceiver(r)
	handler := pr.Handler()

	req := httptest.NewRequest(http.MethodPost, "/v1/traces", strings.NewReader("invalid"))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestProtobufReceiver_HandleMetrics(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()
	pr := otel.NewOTLPProtobufReceiver(r)
	handler := pr.Handler()

	payload := otel.OTLPMetricsPayload{
		ResourceMetrics: []otel.ResourceMetric{{
			Resource: otel.OTLPResource{
				Attributes: []otel.OTLPAttribute{{Key: "service.name", Value: otel.OTLPAttrValue{StringValue: "my-svc"}}},
			},
			ScopeMetrics: []otel.ScopeMetric{{
				Metrics: []otel.OTLPMetric{{Name: "cpu_usage", Unit: "percent"}},
			}},
		}},
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/v1/metrics", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

// --- Concurrent safety tests ---

func TestConcurrent_IngestBatchAndDrain(t *testing.T) {
	t.Parallel()
	r := otel.NewOTLPReceiver()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.IngestBatch([]otel.IngestedSpan{
				{SpanID: "s1"},
				{SpanID: "s2"},
			})
		}()
	}
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.Drain()
		}()
	}
	wg.Wait()
}
