// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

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
