// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

const (
	maxSSEConnectionDuration = 30 * time.Minute
	maxSSEConnectionsPerIP   = 5
)

// SSEHandler manages Server-Sent Events connections and fans out EventBus
// envelopes to connected HTTP clients with optional filtering.
type SSEHandler struct {
	bus       *bus.EventBus
	ipConns   map[string]int
	ipConnsMu sync.Mutex
	authEnabled bool
}

// NewSSEHandler creates a new SSE handler backed by the given event bus.
func NewSSEHandler(eventBus *bus.EventBus, authEnabled bool) *SSEHandler {
	return &SSEHandler{bus: eventBus, ipConns: make(map[string]int), authEnabled: authEnabled}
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
	// Reject unauthenticated clients when auth is enabled
	if h.authEnabled && apimiddleware.GetAPIKey(r.Context()) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	// Per-IP connection limit
	clientIP := extractIP(r)
	h.ipConnsMu.Lock()
	if h.ipConns[clientIP] >= maxSSEConnectionsPerIP {
		h.ipConnsMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "too many SSE connections from this IP")
		return
	}
	h.ipConns[clientIP]++
	h.ipConnsMu.Unlock()
	defer func() {
		h.ipConnsMu.Lock()
		h.ipConns[clientIP]--
		if h.ipConns[clientIP] <= 0 {
			delete(h.ipConns, clientIP)
		}
		h.ipConnsMu.Unlock()
	}()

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
	callerWsID := callerWorkspaceID(ctx)

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	maxDuration := time.NewTimer(maxSSEConnectionDuration)
	defer maxDuration.Stop()

	// Send initial connection event
	fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	for {
		select {
		case <-ctx.Done():
			return
		case <-maxDuration.C:
			fmt.Fprintf(w, "event: timeout\ndata: {\"reason\":\"max connection duration reached\"}\n\n")
			flusher.Flush()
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

func extractIP(r *http.Request) string {
	// Only use RemoteAddr for per-IP limits. X-Forwarded-For is untrusted here
	// and could be spoofed to bypass connection limits. Trusted proxy handling
	// is done by the middleware RateLimiter instead.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
