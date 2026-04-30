// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graphql

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// SubscriptionHandler implements GraphQL subscriptions over Server-Sent Events
// following the graphql-sse specification. It subscribes to the EventBus and
// pushes events matching the requested subscription fields.
type SubscriptionHandler struct {
	bus *bus.EventBus
}

// NewSubscriptionHandler creates a GraphQL subscription handler.
func NewSubscriptionHandler(eventBus *bus.EventBus) *SubscriptionHandler {
	return &SubscriptionHandler{bus: eventBus}
}

type subscriptionRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

type subscriptionEvent struct {
	Data interface{} `json:"data"`
}

// ServeHTTP handles GraphQL subscription requests over SSE.
// Clients POST their subscription query and receive a text/event-stream response.
func (h *SubscriptionHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	// Parse subscription request
	var req subscriptionRequest
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"errors":[{"message":"invalid request"}]}`, http.StatusBadRequest)
			return
		}
	}

	// Determine subscription type from query
	subType := detectSubscriptionType(req.Query)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	sub := h.bus.Subscribe()
	ctx := r.Context()

	// Extract workspace ID for cross-tenant isolation
	var callerWsID string
	if apiKey := apimiddleware.GetAPIKey(ctx); apiKey != nil {
		callerWsID = apiKey.WorkspaceID
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case envelope, ok := <-sub:
			if !ok {
				return
			}
			// Workspace isolation: skip events from other workspaces
			if callerWsID != "" && envelope.WorkspaceID != "" && envelope.WorkspaceID != callerWsID {
				continue
			}
			event := mapEnvelopeToSubscription(envelope, subType)
			if event == nil {
				continue
			}
			data, err := json.Marshal(subscriptionEvent{Data: event})
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: next\ndata: %s\n\n", data)
			flusher.Flush()
		}
	}
}

type subscriptionType int

const (
	subAll subscriptionType = iota
	subQueueStatusChanged
	subNewIncident
	subWorkerPoolScaled
)

func detectSubscriptionType(query string) subscriptionType {
	if query == "" {
		return subAll
	}
	if contains(query, "queueStatusChanged") {
		return subQueueStatusChanged
	}
	if contains(query, "newIncident") {
		return subNewIncident
	}
	if contains(query, "workerPoolScaled") {
		return subWorkerPoolScaled
	}
	return subAll
}

func mapEnvelopeToSubscription(envelope domain.Envelope, subType subscriptionType) map[string]interface{} {
	switch subType {
	case subQueueStatusChanged:
		if envelope.EntityType != "queue" {
			return nil
		}
		return map[string]interface{}{
			"queueStatusChanged": map[string]interface{}{
				"queueId":    envelope.EntityID,
				"status":     envelope.Normalized.Status,
				"eventType":  envelope.EventType,
				"occurredAt": envelope.OccurredAt.Format(time.RFC3339),
				"metadata":   envelope.SourceMetadata,
			},
		}
	case subNewIncident:
		if envelope.EntityType != "incident" {
			return nil
		}
		return map[string]interface{}{
			"newIncident": map[string]interface{}{
				"incidentId": envelope.EntityID,
				"eventType":  envelope.EventType,
				"occurredAt": envelope.OccurredAt.Format(time.RFC3339),
				"metadata":   envelope.SourceMetadata,
			},
		}
	case subWorkerPoolScaled:
		if envelope.EntityType != "worker" {
			return nil
		}
		return map[string]interface{}{
			"workerPoolScaled": map[string]interface{}{
				"workerId":   envelope.EntityID,
				"status":     envelope.Normalized.Status,
				"eventType":  envelope.EventType,
				"occurredAt": envelope.OccurredAt.Format(time.RFC3339),
				"metadata":   envelope.SourceMetadata,
			},
		}
	default:
		return map[string]interface{}{
			"event": map[string]interface{}{
				"entityType": envelope.EntityType,
				"entityId":   envelope.EntityID,
				"eventType":  envelope.EventType,
				"occurredAt": envelope.OccurredAt.Format(time.RFC3339),
				"metadata":   envelope.SourceMetadata,
			},
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
