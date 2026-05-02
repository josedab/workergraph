// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package otel provides OpenTelemetry instrumentation and collector integration.
package otel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// TracerName is the instrumentation scope name for WorkerGraph.
const TracerName = "github.com/workergraph/workergraph"

// Span represents a lightweight trace span for instrumentation.
type Span struct {
	TraceID   string            `json:"trace_id"`
	SpanID    string            `json:"span_id"`
	Name      string            `json:"name"`
	StartTime time.Time         `json:"start_time"`
	EndTime   time.Time         `json:"end_time"`
	Status    string            `json:"status"`
	Attrs     map[string]string `json:"attrs"`
}

// Config holds OpenTelemetry configuration.
type Config struct {
	Enabled      bool    `yaml:"enabled" json:"enabled"`
	Endpoint     string  `yaml:"endpoint" json:"endpoint"`
	ServiceName  string  `yaml:"service_name" json:"service_name"`
	SampleRate   float64 `yaml:"sample_rate" json:"sample_rate"`
	InsecureGRPC bool    `yaml:"insecure_grpc" json:"insecure_grpc"`
}

// DefaultConfig returns sensible OTel defaults.
func DefaultConfig() Config {
	return Config{
		Enabled:     false,
		Endpoint:    "localhost:4317",
		ServiceName: "workergraph",
		SampleRate:  1.0,
	}
}

// Tracer provides span creation and management for the WorkerGraph application.
type Tracer struct {
	cfg      Config
	enabled  bool
	exporter *OTLPExporter
}

// NewTracer creates a tracer with the given configuration.
func NewTracer(cfg Config) *Tracer {
	return &Tracer{cfg: cfg, enabled: cfg.Enabled}
}

// SetExporter connects the tracer to an OTLPExporter for span export.
func (t *Tracer) SetExporter(e *OTLPExporter) {
	t.exporter = e
}

// StartSpan begins a new span and returns it with an updated context.
func (t *Tracer) StartSpan(ctx context.Context, name string, attrs ...string) (context.Context, *SpanHandle) {
	if !t.enabled {
		return ctx, &SpanHandle{noop: true}
	}
	traceID := newTraceID()
	spanID := newSpanID()
	if tc, ok := TraceContextFromContext(ctx); ok {
		traceID = tc.TraceID
	}
	span := &Span{
		TraceID:   traceID,
		SpanID:    spanID,
		Name:      name,
		StartTime: time.Now().UTC(),
		Status:    "ok",
		Attrs:     parseAttrs(attrs),
	}
	slog.Debug("otel: span started", "name", name)
	return context.WithValue(ctx, spanKey{}, span), &SpanHandle{span: span, exporter: t.exporter}
}

type spanKey struct{}

// SpanHandle provides methods to end and annotate a span.
type SpanHandle struct {
	span     *Span
	noop     bool
	exporter *OTLPExporter
}

// End completes the span and exports it if an exporter is configured.
func (h *SpanHandle) End() {
	if h.noop || h.span == nil {
		return
	}
	h.span.EndTime = time.Now().UTC()
	slog.Debug("otel: span ended", "name", h.span.Name, "duration", h.span.EndTime.Sub(h.span.StartTime))
	if h.exporter != nil {
		h.exporter.RecordSpan(*h.span)
	}
}

// SetError marks the span as errored.
func (h *SpanHandle) SetError(err error) {
	if h.noop || h.span == nil || err == nil {
		return
	}
	h.span.Status = "error"
	h.span.Attrs["error"] = err.Error()
}

// SetAttr adds an attribute to the span.
func (h *SpanHandle) SetAttr(key, value string) {
	if h.noop || h.span == nil {
		return
	}
	h.span.Attrs[key] = value
}

func parseAttrs(pairs []string) map[string]string {
	attrs := make(map[string]string)
	for i := 0; i+1 < len(pairs); i += 2 {
		attrs[pairs[i]] = pairs[i+1]
	}
	return attrs
}

// Middleware returns HTTP middleware that creates spans for each request.
func Middleware(tracer *Tracer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, span := tracer.StartSpan(r.Context(), "http.request",
				"http.method", r.Method,
				"http.path", r.URL.Path,
			)
			defer span.End()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// MetricPoint represents a single metric measurement emitted via OTLP.
type MetricPoint struct {
	Name      string            `json:"name"`
	Value     float64           `json:"value"`
	Labels    map[string]string `json:"labels"`
	Timestamp time.Time         `json:"timestamp"`
}

// MetricsEmitter collects and emits metrics in OTel format.
type MetricsEmitter struct {
	tracer *Tracer
	points []MetricPoint
}

// NewMetricsEmitter creates a new metrics emitter.
func NewMetricsEmitter(tracer *Tracer) *MetricsEmitter {
	return &MetricsEmitter{tracer: tracer}
}

// Record records a metric data point.
func (m *MetricsEmitter) Record(name string, value float64, labels map[string]string) {
	if !m.tracer.enabled {
		return
	}
	m.points = append(m.points, MetricPoint{
		Name:      name,
		Value:     value,
		Labels:    labels,
		Timestamp: time.Now().UTC(),
	})
}

// Flush sends all pending metrics (placeholder for OTLP exporter).
func (m *MetricsEmitter) Flush() {
	if len(m.points) > 0 {
		slog.Debug("otel: flushing metrics", "count", len(m.points))
		m.points = m.points[:0]
	}
}

// traceIDKey is the context key for trace context propagation.
type traceIDKey struct{}

// TraceContext holds propagated trace identifiers for linking queue events
// to application traces across service boundaries.
type TraceContext struct {
	TraceID  string `json:"trace_id"`
	SpanID   string `json:"span_id"`
	ParentID string `json:"parent_id,omitempty"`
	Sampled  bool   `json:"sampled"`
}

// WithTraceContext injects trace context into a context.Context.
func WithTraceContext(ctx context.Context, tc TraceContext) context.Context {
	return context.WithValue(ctx, traceIDKey{}, tc)
}

// TraceContextFromContext extracts trace context, returning an empty value if absent.
func TraceContextFromContext(ctx context.Context) (TraceContext, bool) {
	tc, ok := ctx.Value(traceIDKey{}).(TraceContext)
	return tc, ok
}

// ExtractTraceContext parses W3C traceparent header into a TraceContext.
func ExtractTraceContext(r *http.Request) TraceContext {
	tp := r.Header.Get("Traceparent")
	if tp == "" {
		return TraceContext{TraceID: newTraceID(), SpanID: newSpanID(), Sampled: true}
	}
	// Parse "00-traceID-spanID-flags"
	parts := splitTraceparent(tp)
	if len(parts) != 4 {
		return TraceContext{TraceID: newTraceID(), SpanID: newSpanID(), Sampled: true}
	}
	return TraceContext{
		TraceID:  parts[1],
		SpanID:   newSpanID(),
		ParentID: parts[2],
		Sampled:  parts[3] == "01",
	}
}

// InjectTraceContext sets the W3C traceparent header on the request.
func InjectTraceContext(r *http.Request, tc TraceContext) {
	flags := "00"
	if tc.Sampled {
		flags = "01"
	}
	r.Header.Set("Traceparent", "00-"+tc.TraceID+"-"+tc.SpanID+"-"+flags)
}

func splitTraceparent(tp string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(tp); i++ {
		if i == len(tp) || tp[i] == '-' {
			parts = append(parts, tp[start:i])
			start = i + 1
		}
	}
	return parts
}

func newTraceID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "00000000000000000000000000000000"
	}
	return hex.EncodeToString(buf)
}

func newSpanID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(buf)
}

// TracePropagationMiddleware extracts trace context from incoming requests
// and injects it into the request context for downstream propagation.
func TracePropagationMiddleware(tracer *Tracer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tc := ExtractTraceContext(r)
			ctx := WithTraceContext(r.Context(), tc)
			ctx, span := tracer.StartSpan(ctx, "http.request",
				"http.method", r.Method,
				"http.path", r.URL.Path,
				"trace.id", tc.TraceID,
			)
			defer span.End()
			w.Header().Set("Traceparent", "00-"+tc.TraceID+"-"+tc.SpanID+"-01")
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RecordAdapterPoll records a metric for an adapter poll cycle.
func (m *MetricsEmitter) RecordAdapterPoll(adapterName string, eventCount int, duration time.Duration, errored bool) {
	if !m.tracer.enabled {
		return
	}
	status := "ok"
	if errored {
		status = "error"
	}
	labels := map[string]string{"adapter": adapterName, "status": status}
	now := time.Now().UTC()
	m.points = append(m.points,
		MetricPoint{Name: "workergraph.adapter.poll_duration_ms", Value: float64(duration.Milliseconds()), Labels: labels, Timestamp: now},
		MetricPoint{Name: "workergraph.adapter.events_per_poll", Value: float64(eventCount), Labels: labels, Timestamp: now},
	)
}

// RecordDetectionRun records metrics for a detection engine cycle.
func (m *MetricsEmitter) RecordDetectionRun(detectorName string, incidentCount int, duration time.Duration) {
	if !m.tracer.enabled {
		return
	}
	labels := map[string]string{"detector": detectorName}
	now := time.Now().UTC()
	m.points = append(m.points,
		MetricPoint{Name: "workergraph.detector.run_duration_ms", Value: float64(duration.Milliseconds()), Labels: labels, Timestamp: now},
		MetricPoint{Name: "workergraph.detector.incidents_found", Value: float64(incidentCount), Labels: labels, Timestamp: now},
	)
}

// RecordAPIRequest records metrics for an API request.
func (m *MetricsEmitter) RecordAPIRequest(method, path string, statusCode int, duration time.Duration) {
	if !m.tracer.enabled {
		return
	}
	labels := map[string]string{
		"method":      method,
		"path":        path,
		"status_code": fmt.Sprintf("%d", statusCode),
	}
	now := time.Now().UTC()
	m.points = append(m.points,
		MetricPoint{Name: "workergraph.api.request_duration_ms", Value: float64(duration.Milliseconds()), Labels: labels, Timestamp: now},
		MetricPoint{Name: "workergraph.api.request_count", Value: 1, Labels: labels, Timestamp: now},
	)
}

// RecordStoreOperation records metrics for a store operation.
func (m *MetricsEmitter) RecordStoreOperation(storeType, operation string, duration time.Duration, errored bool) {
	if !m.tracer.enabled {
		return
	}
	status := "ok"
	if errored {
		status = "error"
	}
	labels := map[string]string{"store": storeType, "operation": operation, "status": status}
	now := time.Now().UTC()
	m.points = append(m.points,
		MetricPoint{Name: "workergraph.store.operation_duration_ms", Value: float64(duration.Milliseconds()), Labels: labels, Timestamp: now},
	)
}

// InstrumentedMiddleware returns HTTP middleware that creates spans and records API metrics.
func InstrumentedMiddleware(tracer *Tracer, emitter *MetricsEmitter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tc := ExtractTraceContext(r)
			ctx := WithTraceContext(r.Context(), tc)
			ctx, span := tracer.StartSpan(ctx, "http.request",
				"http.method", r.Method,
				"http.path", r.URL.Path,
				"trace.id", tc.TraceID,
			)
			start := time.Now()
			rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			defer func() {
				span.End()
				if emitter != nil {
					emitter.RecordAPIRequest(r.Method, r.URL.Path, rw.statusCode, time.Since(start))
				}
			}()
			w.Header().Set("Traceparent", "00-"+tc.TraceID+"-"+tc.SpanID+"-01")
			next.ServeHTTP(rw, r.WithContext(ctx))
			if rw.statusCode >= 400 {
				span.SetAttr("http.status_code", fmt.Sprintf("%d", rw.statusCode))
			}
		})
	}
}

// responseWriter wraps http.ResponseWriter to capture status codes.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
