// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package oteladapter implements the WorkerGraph adapter for OpenTelemetry span ingestion.
package oteladapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config configures the OTel span ingestion adapter.
type Config struct {
	ListenAddr  string
	WorkspaceID string
}

// OTelSpan represents an incoming OTel span with messaging semantic conventions.
type OTelSpan struct {
	TraceID    string            `json:"trace_id"`
	SpanID     string            `json:"span_id"`
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	StartTime  time.Time         `json:"start_time"`
	EndTime    time.Time         `json:"end_time"`
	Status     string            `json:"status"`
	Attributes map[string]string `json:"attributes"`
}

// OTelAdapter ingests OTel spans tagged with messaging.* semantic conventions
// and maps them to WorkerGraph entities.
type OTelAdapter struct {
	cfg     Config
	mu      sync.Mutex
	buffer  []domain.Envelope
	seq     uint64
}

// New creates a new OTel adapter.
func New(cfg Config) *OTelAdapter {
	if cfg.WorkspaceID == "" {
		cfg.WorkspaceID = "otel"
	}
	return &OTelAdapter{cfg: cfg}
}

func (a *OTelAdapter) Name() string { return "otel" }
func (a *OTelAdapter) Kind() string { return "otel" }

// IngestHandler returns an HTTP handler for receiving OTel spans via HTTP/JSON.
func (a *OTelAdapter) IngestHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var spans []OTelSpan
		if err := json.NewDecoder(r.Body).Decode(&spans); err != nil {
			http.Error(w, "invalid span payload", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		envelopes := a.convertSpans(spans)
		a.mu.Lock()
		a.buffer = append(a.buffer, envelopes...)
		a.mu.Unlock()

		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]int{"accepted": len(envelopes)})
	}
}

func (a *OTelAdapter) convertSpans(spans []OTelSpan) []domain.Envelope {
	var envelopes []domain.Envelope
	for _, span := range spans {
		a.seq++
		now := time.Now().UTC()

		// Map messaging.system spans to queues
		if system, ok := span.Attributes["messaging.system"]; ok {
			dest := span.Attributes["messaging.destination.name"]
			if dest == "" {
				dest = span.Attributes["messaging.destination"]
			}
			if dest == "" {
				continue
			}

			queueID := fmt.Sprintf("%s:otel:%s", a.cfg.WorkspaceID, dest)
			status := string(domain.QueueStatusHealthy)
			if span.Status == "error" {
				status = string(domain.QueueStatusDegraded)
			}

			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("otel-queue-%s-%d", dest, a.seq),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: mapTechnology(system), AdapterVersion: "otel-v1"},
				EntityType:  "queue",
				EntityID:    queueID,
				EventType:   "queue.snapshot",
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{QueueID: queueID, Status: status},
				SourceMetadata: map[string]interface{}{
					"name":        dest,
					"environment": span.Attributes["deployment.environment"],
					"status":      status,
					"trace_id":    span.TraceID,
					"span_id":     span.SpanID,
				},
			})
		}

		// Map consumer spans to workers
		if span.Kind == "CONSUMER" {
			consumerGroup := span.Attributes["messaging.consumer.group"]
			if consumerGroup == "" {
				consumerGroup = span.Attributes["messaging.consumer_group"]
			}
			if consumerGroup == "" {
				consumerGroup = "default"
			}
			workerID := fmt.Sprintf("%s:otel:worker-%s", a.cfg.WorkspaceID, consumerGroup)
			workerStatus := string(domain.WorkerStatusBusy)
			if span.Status == "error" {
				workerStatus = string(domain.WorkerStatusIdle)
			}

			envelopes = append(envelopes, domain.Envelope{
				EventID:     fmt.Sprintf("otel-worker-%s-%d", consumerGroup, a.seq),
				WorkspaceID: a.cfg.WorkspaceID,
				Source:      domain.SourceInfo{Technology: domain.TechnologyGeneric, AdapterVersion: "otel-v1"},
				EntityType:  "worker",
				EntityID:    workerID,
				EventType:   "worker.heartbeat",
				OccurredAt:  now,
				Normalized:  domain.NormalizedData{WorkerID: workerID, Status: workerStatus},
				SourceMetadata: map[string]interface{}{
					"pool_id":   consumerGroup,
					"host":      span.Attributes["host.name"],
					"region":    span.Attributes["cloud.region"],
					"occupancy": 0.5,
					"trace_id":  span.TraceID,
				},
			})
		}
	}
	return envelopes
}

func mapTechnology(system string) domain.Technology {
	switch system {
	case "kafka":
		return domain.TechnologyKafka
	case "aws_sqs", "sqs":
		return domain.TechnologySQS
	case "rabbitmq", "celery":
		return domain.TechnologyCelery
	case "redis", "sidekiq":
		return domain.TechnologySidekiq
	case "bullmq":
		return domain.TechnologyBullMQ
	default:
		return domain.TechnologyGeneric
	}
}

func (a *OTelAdapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	envelopes := a.buffer
	a.buffer = nil
	return envelopes, nil
}

func (a *OTelAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				envelopes, _ := a.Poll(ctx, time.Time{})
				for _, e := range envelopes {
					select {
					case <-ctx.Done():
						return
					case sink <- e:
					}
				}
			}
		}
	}()
	return done, nil
}

func (a *OTelAdapter) Health(_ context.Context) (adapter.HealthStatus, error) {
	return adapter.HealthStatus{Healthy: true, Message: "otel adapter ready", LastCheckAt: time.Now().UTC()}, nil
}
