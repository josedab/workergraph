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

	serviceName := e.cfg.ServiceName
	endpoint := e.cfg.Endpoint
	e.mu.Unlock()

	if len(spans) == 0 && len(metrics) == 0 {
		return nil
	}

	batch := OTLPBatch{
		ServiceName: serviceName,
		Spans:       spans,
		Metrics:     metrics,
		ExportedAt:  time.Now().UTC(),
	}

	slog.Debug("otel: exporting batch", "spans", len(spans), "metrics", len(metrics), "endpoint", endpoint)

	if endpoint == "" {
		slog.Debug("otel: no endpoint configured, batch discarded", "spans", len(batch.Spans), "metrics", len(batch.Metrics))
		return nil
	}

	body, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("otel: marshal batch: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("otel: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		slog.Error("otel: export failed", "error", err, "spans", len(batch.Spans), "metrics", len(batch.Metrics))
		return fmt.Errorf("otel: POST to %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		slog.Error("otel: export rejected", "status", resp.StatusCode, "endpoint", endpoint)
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
