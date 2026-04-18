package otel

import (
	"context"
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
	cfg     Config
	enabled bool
}

// NewTracer creates a tracer with the given configuration.
func NewTracer(cfg Config) *Tracer {
	return &Tracer{cfg: cfg, enabled: cfg.Enabled}
}

// StartSpan begins a new span and returns it with an updated context.
func (t *Tracer) StartSpan(ctx context.Context, name string, attrs ...string) (context.Context, *SpanHandle) {
	if !t.enabled {
		return ctx, &SpanHandle{noop: true}
	}
	span := &Span{
		Name:      name,
		StartTime: time.Now().UTC(),
		Status:    "ok",
		Attrs:     parseAttrs(attrs),
	}
	slog.Debug("otel: span started", "name", name)
	return context.WithValue(ctx, spanKey{}, span), &SpanHandle{span: span}
}

type spanKey struct{}

// SpanHandle provides methods to end and annotate a span.
type SpanHandle struct {
	span *Span
	noop bool
}

// End completes the span.
func (h *SpanHandle) End() {
	if h.noop || h.span == nil {
		return
	}
	h.span.EndTime = time.Now().UTC()
	slog.Debug("otel: span ended", "name", h.span.Name, "duration", h.span.EndTime.Sub(h.span.StartTime))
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
