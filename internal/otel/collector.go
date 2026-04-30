// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// OTLPExporter exports WorkerGraph metrics and traces as OTLP-compatible payloads
// to a configurable collector endpoint.
type OTLPExporter struct {
	cfg        Config
	mu         sync.Mutex
	spans      []Span
	metrics    []MetricPoint
	httpClient *http.Client
}

// NewOTLPExporter creates an exporter that batches and sends OTLP data.
func NewOTLPExporter(cfg Config) *OTLPExporter {
	return &OTLPExporter{
		cfg:     cfg,
		spans:   make([]Span, 0, 256),
		metrics: make([]MetricPoint, 0, 256),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// RecordSpan buffers a span for export.
func (e *OTLPExporter) RecordSpan(span Span) {
	if !e.cfg.Enabled {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.spans = append(e.spans, span)
}

// RecordMetric buffers a metric point for export.
func (e *OTLPExporter) RecordMetric(point MetricPoint) {
	if !e.cfg.Enabled {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.metrics = append(e.metrics, point)
}

// OTLPBatch represents a batch of spans and metrics for OTLP export.
type OTLPBatch struct {
	ServiceName string        `json:"service_name"`
	Spans       []Span        `json:"spans,omitempty"`
	Metrics     []MetricPoint `json:"metrics,omitempty"`
	ExportedAt  time.Time     `json:"exported_at"`
}

// Flush sends all buffered spans and metrics to the OTLP endpoint.
func (e *OTLPExporter) Flush(ctx context.Context) error {
	if !e.cfg.Enabled {
		return nil
	}

	e.mu.Lock()
	spans := make([]Span, len(e.spans))
	copy(spans, e.spans)
	e.spans = e.spans[:0]

	metrics := make([]MetricPoint, len(e.metrics))
	copy(metrics, e.metrics)
	e.metrics = e.metrics[:0]
	e.mu.Unlock()

	if len(spans) == 0 && len(metrics) == 0 {
		return nil
	}

	batch := OTLPBatch{
		ServiceName: e.cfg.ServiceName,
		Spans:       spans,
		Metrics:     metrics,
		ExportedAt:  time.Now().UTC(),
	}

	slog.Debug("otel: exporting batch", "spans", len(spans), "metrics", len(metrics), "endpoint", e.cfg.Endpoint)

	if e.cfg.Endpoint == "" {
		slog.Debug("otel: no endpoint configured, batch discarded", "spans", len(batch.Spans), "metrics", len(batch.Metrics))
		return nil
	}

	body, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("otel: marshal batch: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("otel: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		slog.Error("otel: export failed", "error", err, "spans", len(batch.Spans), "metrics", len(batch.Metrics))
		return fmt.Errorf("otel: POST to %s: %w", e.cfg.Endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		slog.Error("otel: export rejected", "status", resp.StatusCode, "endpoint", e.cfg.Endpoint)
		return fmt.Errorf("otel: endpoint returned %d", resp.StatusCode)
	}

	slog.Debug("otel: batch exported", "status", resp.StatusCode, "spans", len(batch.Spans), "metrics", len(batch.Metrics))
	return nil
}

// Run starts the periodic flush loop.
func (e *OTLPExporter) Run(ctx context.Context) error {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Final flush on shutdown
			if err := e.Flush(context.Background()); err != nil {
				slog.Error("otel: final flush failed", "error", err)
			}
			return ctx.Err()
		case <-ticker.C:
			if err := e.Flush(ctx); err != nil {
				slog.Error("otel: flush failed", "error", err)
			}
		}
	}
}

// PendingSpans returns the number of buffered spans.
func (e *OTLPExporter) PendingSpans() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.spans)
}

// PendingMetrics returns the number of buffered metrics.
func (e *OTLPExporter) PendingMetrics() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.metrics)
}

// RecordQueueMetrics records standard WorkerGraph queue metrics for OTLP export.
func (e *OTLPExporter) RecordQueueMetrics(queueID string, backlogDepth int, retryRate, riskScore float64) {
	now := time.Now().UTC()
	labels := map[string]string{"queue_id": queueID}

	e.RecordMetric(MetricPoint{Name: "workergraph.queue.backlog_depth", Value: float64(backlogDepth), Labels: labels, Timestamp: now})
	e.RecordMetric(MetricPoint{Name: "workergraph.queue.retry_rate", Value: retryRate, Labels: labels, Timestamp: now})
	e.RecordMetric(MetricPoint{Name: "workergraph.queue.risk_score", Value: riskScore, Labels: labels, Timestamp: now})
}

// RecordJobLifecycleSpan records a job lifecycle span for OTLP export.
func (e *OTLPExporter) RecordJobLifecycleSpan(jobID, queueID, status string, start, end time.Time) {
	e.RecordSpan(Span{
		TraceID:   fmt.Sprintf("job-%s", jobID),
		SpanID:    fmt.Sprintf("lifecycle-%s", jobID),
		Name:      "job.lifecycle",
		StartTime: start,
		EndTime:   end,
		Status:    status,
		Attrs: map[string]string{
			"job.id":    jobID,
			"queue.id":  queueID,
			"job.status": status,
		},
	})
}

// OTLPReceiver ingests OTLP spans from instrumented worker applications.
type OTLPReceiver struct {
	mu    sync.Mutex
	spans []IngestedSpan
}

// IngestedSpan represents an OTLP span received from an external application.
type IngestedSpan struct {
	TraceID      string            `json:"trace_id"`
	SpanID       string            `json:"span_id"`
	ParentSpanID string            `json:"parent_span_id"`
	ServiceName  string            `json:"service_name"`
	OperationName string           `json:"operation_name"`
	StartTime    time.Time         `json:"start_time"`
	EndTime      time.Time         `json:"end_time"`
	Status       string            `json:"status"`
	Attributes   map[string]string `json:"attributes"`
	IngestedAt   time.Time         `json:"ingested_at"`
}

// NewOTLPReceiver creates a receiver for ingesting external OTLP spans.
func NewOTLPReceiver() *OTLPReceiver {
	return &OTLPReceiver{
		spans: make([]IngestedSpan, 0, 1024),
	}
}

// Ingest adds a span from an external source.
func (r *OTLPReceiver) Ingest(span IngestedSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if span.IngestedAt.IsZero() {
		span.IngestedAt = time.Now().UTC()
	}
	r.spans = append(r.spans, span)
}

// IngestBatch adds multiple spans at once.
func (r *OTLPReceiver) IngestBatch(spans []IngestedSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for i := range spans {
		if spans[i].IngestedAt.IsZero() {
			spans[i].IngestedAt = now
		}
	}
	r.spans = append(r.spans, spans...)
}

// Drain returns all ingested spans and clears the buffer.
func (r *OTLPReceiver) Drain() []IngestedSpan {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]IngestedSpan, len(r.spans))
	copy(result, r.spans)
	r.spans = r.spans[:0]
	return result
}

// Pending returns the number of buffered ingested spans.
func (r *OTLPReceiver) Pending() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.spans)
}

// HTTPHandler returns an HTTP handler for the OTLP receiver endpoint.
func (r *OTLPReceiver) HTTPHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, 10<<20) // 10MB limit

		var spans []IngestedSpan
		if err := json.NewDecoder(req.Body).Decode(&spans); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		r.IngestBatch(spans)
		w.WriteHeader(http.StatusAccepted)
		if _, err := w.Write([]byte(fmt.Sprintf(`{"accepted":%d}`, len(spans)))); err != nil {
			slog.Error("otel: failed to write response", "error", err)
		}
	}
}

// TopologyEdge represents a discovered dependency between two services/queues.
type TopologyEdge struct {
	FromService string    `json:"from_service"`
	ToService   string    `json:"to_service"`
	Relation    string    `json:"relation"`
	Weight      float64   `json:"weight"`
	DiscoveredAt time.Time `json:"discovered_at"`
}

// TopologyDiscovery builds queue dependency graphs from span parent-child relationships.
type TopologyDiscovery struct {
	mu    sync.RWMutex
	edges map[string]TopologyEdge // key: "from->to"
}

// NewTopologyDiscovery creates a topology discovery engine.
func NewTopologyDiscovery() *TopologyDiscovery {
	return &TopologyDiscovery{
		edges: make(map[string]TopologyEdge),
	}
}

// DiscoverFromSpans analyzes ingested spans to discover queue/service dependencies.
func (td *TopologyDiscovery) DiscoverFromSpans(spans []IngestedSpan) []TopologyEdge {
	// Build span index by spanID
	spanByID := make(map[string]*IngestedSpan, len(spans))
	for i := range spans {
		spanByID[spans[i].SpanID] = &spans[i]
	}

	td.mu.Lock()
	defer td.mu.Unlock()

	var discovered []TopologyEdge
	now := time.Now().UTC()

	for _, span := range spans {
		if span.ParentSpanID == "" {
			continue
		}
		parent, ok := spanByID[span.ParentSpanID]
		if !ok {
			continue
		}

		fromService := parent.ServiceName
		toService := span.ServiceName
		if fromService == "" || toService == "" || fromService == toService {
			continue
		}

		// Extract queue info from attributes if available
		if q, ok := parent.Attributes["queue.name"]; ok {
			fromService = q
		}
		if q, ok := span.Attributes["queue.name"]; ok {
			toService = q
		}

		key := fmt.Sprintf("%s->%s", fromService, toService)
		existing, exists := td.edges[key]
		if exists {
			existing.Weight += 1.0
			td.edges[key] = existing
		} else {
			edge := TopologyEdge{
				FromService:  fromService,
				ToService:    toService,
				Relation:     "parent_child",
				Weight:       1.0,
				DiscoveredAt: now,
			}
			td.edges[key] = edge
			discovered = append(discovered, edge)
		}
	}

	return discovered
}

// GetTopology returns all discovered topology edges.
func (td *TopologyDiscovery) GetTopology() []TopologyEdge {
	td.mu.RLock()
	defer td.mu.RUnlock()

	edges := make([]TopologyEdge, 0, len(td.edges))
	for _, e := range td.edges {
		edges = append(edges, e)
	}
	return edges
}

// CollectorBridge integrates the OTLP exporter, receiver, and topology discovery.
type CollectorBridge struct {
	Exporter       *OTLPExporter
	Receiver       *OTLPReceiver
	Topology       *TopologyDiscovery
	EnvelopeMapper *EnvelopeMapper
	cfg            Config
}

// NewCollectorBridge creates a fully configured OTEL collector bridge.
func NewCollectorBridge(cfg Config) *CollectorBridge {
	return &CollectorBridge{
		Exporter:       NewOTLPExporter(cfg),
		Receiver:       NewOTLPReceiver(),
		Topology:       NewTopologyDiscovery(),
		EnvelopeMapper: NewEnvelopeMapper(),
		cfg:            cfg,
	}
}

// Run starts the bridge: exporter flush loop and periodic topology discovery.
func (cb *CollectorBridge) Run(ctx context.Context) error {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered in topology discovery goroutine", "error", r)
			}
		}()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				spans := cb.Receiver.Drain()
				if len(spans) > 0 {
					discovered := cb.Topology.DiscoverFromSpans(spans)
					if len(discovered) > 0 {
						slog.Info("otel: topology edges discovered", "count", len(discovered))
					}
					envelopes := cb.EnvelopeMapper.MapSpansToEnvelopes(spans)
					if len(envelopes) > 0 {
						slog.Info("otel: mapped spans to envelopes", "count", len(envelopes))
					}
				}
			}
		}
	}()

	return cb.Exporter.Run(ctx)
}

// DrainEnvelopes returns any envelopes mapped from ingested spans.
func (cb *CollectorBridge) DrainEnvelopes() []MappedEnvelope {
	return cb.EnvelopeMapper.Drain()
}

// MappedEnvelope represents a WorkerGraph envelope derived from an ingested OTLP span.
type MappedEnvelope struct {
	EventID     string            `json:"event_id"`
	WorkspaceID string            `json:"workspace_id"`
	EntityType  string            `json:"entity_type"`
	EntityID    string            `json:"entity_id"`
	EventType   string            `json:"event_type"`
	OccurredAt  time.Time         `json:"occurred_at"`
	TraceID     string            `json:"trace_id"`
	SpanID      string            `json:"span_id"`
	ServiceName string            `json:"service_name"`
	Attributes  map[string]string `json:"attributes"`
}

// EnvelopeMapper converts ingested OTLP spans into WorkerGraph-compatible envelopes.
type EnvelopeMapper struct {
	mu        sync.Mutex
	envelopes []MappedEnvelope
}

// NewEnvelopeMapper creates a new envelope mapper.
func NewEnvelopeMapper() *EnvelopeMapper {
	return &EnvelopeMapper{
		envelopes: make([]MappedEnvelope, 0, 256),
	}
}

// MapSpansToEnvelopes converts ingested spans to WorkerGraph envelopes based
// on span attributes like queue.name, job.id, worker.id.
func (m *EnvelopeMapper) MapSpansToEnvelopes(spans []IngestedSpan) []MappedEnvelope {
	m.mu.Lock()
	defer m.mu.Unlock()

	var mapped []MappedEnvelope
	for _, span := range spans {
		env := MappedEnvelope{
			EventID:     fmt.Sprintf("otlp-%s-%s", span.TraceID, span.SpanID),
			WorkspaceID: attrOrDefault(span.Attributes, "workspace.id", "default"),
			OccurredAt:  span.StartTime,
			TraceID:     span.TraceID,
			SpanID:      span.SpanID,
			ServiceName: span.ServiceName,
			Attributes:  span.Attributes,
		}

		// Classify entity type from span attributes
		switch {
		case span.Attributes["queue.name"] != "":
			env.EntityType = "queue"
			env.EntityID = span.Attributes["queue.name"]
			env.EventType = "queue.observed"
		case span.Attributes["job.id"] != "":
			env.EntityType = "job"
			env.EntityID = span.Attributes["job.id"]
			if span.Status == "error" {
				env.EventType = "job.failed"
			} else {
				env.EventType = "job.completed"
			}
		case span.Attributes["worker.id"] != "":
			env.EntityType = "worker"
			env.EntityID = span.Attributes["worker.id"]
			env.EventType = "worker.heartbeat"
		default:
			env.EntityType = "trace"
			env.EntityID = span.SpanID
			env.EventType = "trace.span"
		}

		mapped = append(mapped, env)
		m.envelopes = append(m.envelopes, env)
	}
	return mapped
}

// Drain returns and clears all buffered mapped envelopes.
func (m *EnvelopeMapper) Drain() []MappedEnvelope {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]MappedEnvelope, len(m.envelopes))
	copy(result, m.envelopes)
	m.envelopes = m.envelopes[:0]
	return result
}

func attrOrDefault(attrs map[string]string, key, def string) string {
	if v, ok := attrs[key]; ok && v != "" {
		return v
	}
	return def
}
