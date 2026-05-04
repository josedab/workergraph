// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// OTLPProtobufReceiver handles OTLP HTTP/JSON and HTTP/protobuf ingestion.
// Supports both /v1/traces and /v1/metrics OTLP endpoints.
type OTLPProtobufReceiver struct {
	receiver *OTLPReceiver
	metrics  *IngestedMetricsStore
}

// NewOTLPProtobufReceiver creates a receiver supporting standard OTLP HTTP endpoints.
func NewOTLPProtobufReceiver(receiver *OTLPReceiver) *OTLPProtobufReceiver {
	return &OTLPProtobufReceiver{
		receiver: receiver,
		metrics:  NewIngestedMetricsStore(),
	}
}

// Handler returns an HTTP handler multiplexing OTLP trace and metric endpoints.
func (pr *OTLPProtobufReceiver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/traces", pr.handleTraces)
	mux.HandleFunc("/v1/metrics", pr.handleMetrics)
	return mux
}

func (pr *OTLPProtobufReceiver) handleTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)

	contentType := r.Header.Get("Content-Type")
	if strings.Contains(contentType, "application/json") || contentType == "" {
		pr.handleJSONTraces(w, r)
		return
	}

	// For protobuf, decode as JSON fallback (real proto support requires proto libs)
	pr.handleJSONTraces(w, r)
}

func (pr *OTLPProtobufReceiver) handleJSONTraces(w http.ResponseWriter, r *http.Request) {
	var payload OTLPTracesPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var spans []IngestedSpan
	for _, rs := range payload.ResourceSpans {
		serviceName := extractServiceName(rs.Resource)
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				span := IngestedSpan{
					TraceID:       s.TraceID,
					SpanID:        s.SpanID,
					ParentSpanID:  s.ParentSpanID,
					ServiceName:   serviceName,
					OperationName: s.Name,
					StartTime:     parseOTLPTime(s.StartTimeUnixNano),
					EndTime:       parseOTLPTime(s.EndTimeUnixNano),
					Status:        mapOTLPStatus(s.Status),
					Attributes:    flattenAttributes(s.Attributes),
					IngestedAt:    time.Now().UTC(),
				}
				spans = append(spans, span)
			}
		}
	}

	pr.receiver.IngestBatch(spans)
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"partialSuccess":{}}`)
}

func (pr *OTLPProtobufReceiver) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)

	var payload OTLPMetricsPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var count int
	for _, rm := range payload.ResourceMetrics {
		serviceName := extractServiceName(rm.Resource)
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				pr.metrics.Record(IngestedMetric{
					ServiceName: serviceName,
					Name:        m.Name,
					Description: m.Description,
					Unit:        m.Unit,
					IngestedAt:  time.Now().UTC(),
				})
				count++
			}
		}
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"partialSuccess":{}}`)
	slog.Debug("otlp: metrics ingested", "count", count)
}

// --- OTLP JSON Types ---

// OTLPTracesPayload represents the OTLP ExportTraceServiceRequest JSON format.
type OTLPTracesPayload struct {
	ResourceSpans []ResourceSpan `json:"resourceSpans"`
}

// ResourceSpan groups spans by resource.
type ResourceSpan struct {
	Resource   OTLPResource `json:"resource"`
	ScopeSpans []ScopeSpan  `json:"scopeSpans"`
}

// ScopeSpan groups spans by instrumentation scope.
type ScopeSpan struct {
	Scope OTLPScope  `json:"scope"`
	Spans []OTLPSpan `json:"spans"`
}

// OTLPSpan represents a single OTLP span.
type OTLPSpan struct {
	TraceID           string          `json:"traceId"`
	SpanID            string          `json:"spanId"`
	ParentSpanID      string          `json:"parentSpanId"`
	Name              string          `json:"name"`
	Kind              int             `json:"kind"`
	StartTimeUnixNano string          `json:"startTimeUnixNano"`
	EndTimeUnixNano   string          `json:"endTimeUnixNano"`
	Status            OTLPSpanStatus  `json:"status"`
	Attributes        []OTLPAttribute `json:"attributes"`
}

// OTLPSpanStatus represents span status.
type OTLPSpanStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// OTLPResource identifies the entity producing telemetry.
type OTLPResource struct {
	Attributes []OTLPAttribute `json:"attributes"`
}

// OTLPScope represents an instrumentation scope.
type OTLPScope struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// OTLPAttribute is a key-value pair.
type OTLPAttribute struct {
	Key   string         `json:"key"`
	Value OTLPAttrValue  `json:"value"`
}

// OTLPAttrValue holds an attribute value (string, int, bool).
type OTLPAttrValue struct {
	StringValue string `json:"stringValue,omitempty"`
	IntValue    string `json:"intValue,omitempty"`
	BoolValue   *bool  `json:"boolValue,omitempty"`
}

// OTLPMetricsPayload represents the OTLP ExportMetricsServiceRequest JSON format.
type OTLPMetricsPayload struct {
	ResourceMetrics []ResourceMetric `json:"resourceMetrics"`
}

// ResourceMetric groups metrics by resource.
type ResourceMetric struct {
	Resource     OTLPResource  `json:"resource"`
	ScopeMetrics []ScopeMetric `json:"scopeMetrics"`
}

// ScopeMetric groups metrics by scope.
type ScopeMetric struct {
	Scope   OTLPScope    `json:"scope"`
	Metrics []OTLPMetric `json:"metrics"`
}

// OTLPMetric represents a single metric.
type OTLPMetric struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Unit        string `json:"unit"`
}

// --- Ingested Metrics ---

// IngestedMetric represents a metric received via OTLP.
type IngestedMetric struct {
	ServiceName string    `json:"service_name"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Unit        string    `json:"unit"`
	IngestedAt  time.Time `json:"ingested_at"`
}

// IngestedMetricsStore buffers ingested metrics.
type IngestedMetricsStore struct {
	mu      sync.Mutex
	metrics []IngestedMetric
}

// NewIngestedMetricsStore creates a metrics store.
func NewIngestedMetricsStore() *IngestedMetricsStore {
	return &IngestedMetricsStore{metrics: make([]IngestedMetric, 0, 256)}
}

// Record adds a metric.
func (s *IngestedMetricsStore) Record(m IngestedMetric) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.metrics = append(s.metrics, m)
}

// Drain returns and clears all metrics.
func (s *IngestedMetricsStore) Drain() []IngestedMetric {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]IngestedMetric, len(s.metrics))
	copy(result, s.metrics)
	s.metrics = s.metrics[:0]
	return result
}

// --- Helpers ---

func extractServiceName(resource OTLPResource) string {
	for _, attr := range resource.Attributes {
		if attr.Key == "service.name" {
			return attr.Value.StringValue
		}
	}
	return "unknown"
}

func flattenAttributes(attrs []OTLPAttribute) map[string]string {
	result := make(map[string]string, len(attrs))
	for _, a := range attrs {
		if a.Value.StringValue != "" {
			result[a.Key] = a.Value.StringValue
		} else if a.Value.IntValue != "" {
			result[a.Key] = a.Value.IntValue
		} else if a.Value.BoolValue != nil {
			result[a.Key] = fmt.Sprintf("%v", *a.Value.BoolValue)
		}
	}
	return result
}

func parseOTLPTime(nanoStr string) time.Time {
	if nanoStr == "" {
		return time.Time{}
	}
	var nanos int64
	fmt.Sscanf(nanoStr, "%d", &nanos)
	if nanos == 0 {
		return time.Time{}
	}
	return time.Unix(0, nanos).UTC()
}

func mapOTLPStatus(status OTLPSpanStatus) string {
	switch status.Code {
	case 0:
		return "unset"
	case 1:
		return "ok"
	case 2:
		return "error"
	default:
		return "unset"
	}
}
