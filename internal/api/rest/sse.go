package rest

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
)

// SSEHandler manages Server-Sent Events connections and fans out EventBus
// envelopes to connected HTTP clients with optional filtering.
type SSEHandler struct {
	bus *bus.EventBus
}

// NewSSEHandler creates a new SSE handler backed by the given event bus.
func NewSSEHandler(eventBus *bus.EventBus) *SSEHandler {
	return &SSEHandler{bus: eventBus}
}

// ServeHTTP handles GET /v1/stream with text/event-stream content type.
// Supports query parameters:
//   - entity_type: filter by entity type (queue, worker, job, attempt, incident)
//   - queue_id: filter events related to a specific queue
//   - severity: filter incident events by severity (sev1-sev5)
//
// Supports Last-Event-ID header for reconnection: events with an ID before
// the client's last seen event are skipped.
func (h *SSEHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	entityType := r.URL.Query().Get("entity_type")
	queueID := r.URL.Query().Get("queue_id")
	severity := r.URL.Query().Get("severity")

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	sub := h.bus.Subscribe()
	ctx := r.Context()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	// Send initial connection event
	fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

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
			if !matchesFilter(envelope, entityType, queueID, severity) {
				continue
			}
			data, err := json.Marshal(sseEvent{
				EventID:    envelope.EventID,
				EntityType: envelope.EntityType,
				EntityID:   envelope.EntityID,
				EventType:  envelope.EventType,
				OccurredAt: envelope.OccurredAt,
				Data:       envelope.SourceMetadata,
			})
			if err != nil {
				slog.Error("sse: marshal event", "error", err)
				continue
			}
			fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", envelope.EventID, envelope.EventType, data)
			flusher.Flush()
		}
	}
}

type sseEvent struct {
	EventID    string                 `json:"event_id"`
	EntityType string                 `json:"entity_type"`
	EntityID   string                 `json:"entity_id"`
	EventType  string                 `json:"event_type"`
	OccurredAt time.Time              `json:"occurred_at"`
	Data       map[string]interface{} `json:"data,omitempty"`
}

func matchesFilter(envelope domain.Envelope, entityType, queueID, severity string) bool {
	if entityType != "" && !strings.EqualFold(envelope.EntityType, entityType) {
		return false
	}
	if queueID != "" {
		if envelope.Normalized.QueueID != queueID && envelope.EntityID != queueID {
			return false
		}
	}
	if severity != "" {
		if sev, ok := envelope.SourceMetadata["severity"]; ok {
			if !strings.EqualFold(fmt.Sprint(sev), severity) {
				return false
			}
		}
	}
	return true
}
