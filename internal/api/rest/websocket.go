// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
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

// WebSocketHandler manages WebSocket connections and fans out EventBus
// envelopes to connected clients with optional filtering. This provides a
// bidirectional alternative to the SSE endpoint, supporting filter updates
// and ping/pong keepalive.
type WebSocketHandler struct {
	bus            *bus.EventBus
	authEnabled    bool
	allowedOrigins map[string]struct{}
	allowAllOrigins bool
	ipConns        map[string]int
	ipConnsMu      sync.Mutex
}

const maxWSConnectionsPerIP = 5

// NewWebSocketHandler creates a new WebSocket handler backed by the given event bus.
func NewWebSocketHandler(eventBus *bus.EventBus, authEnabled bool, corsOrigins []string) *WebSocketHandler {
	allowed := make(map[string]struct{}, len(corsOrigins))
	allowAll := false
	for _, origin := range corsOrigins {
		if origin == "*" {
			allowAll = true
		}
		allowed[origin] = struct{}{}
	}
	return &WebSocketHandler{
		bus:            eventBus,
		authEnabled:    authEnabled,
		allowedOrigins: allowed,
		allowAllOrigins: allowAll,
		ipConns:        make(map[string]int),
	}
}

const (
	wsOpText   = 1
	wsOpClose  = 8
	wsOpPing   = 9
	wsOpPong   = 10
	wsGUID     = "258EAFA5-E914-47DA-95CA-5AB5DC525D41"
	wsPingInterval = 30 * time.Second
)

type wsConn struct {
	conn   net.Conn
	mu     sync.Mutex
}

func (ws *wsConn) writeFrame(opcode byte, payload []byte) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()

	frame := make([]byte, 0, 2+8+len(payload))
	frame = append(frame, 0x80|opcode) // FIN + opcode

	l := len(payload)
	switch {
	case l <= 125:
		frame = append(frame, byte(l))
	case l <= 65535:
		frame = append(frame, 126, byte(l>>8), byte(l))
	default:
		frame = append(frame, 127)
		for i := 7; i >= 0; i-- {
			frame = append(frame, byte(l>>(i*8)))
		}
	}
	frame = append(frame, payload...)

	_, err := ws.conn.Write(frame)
	return err
}

func (ws *wsConn) readFrame() (opcode byte, payload []byte, err error) {
	header := make([]byte, 2)
	if _, err = io.ReadFull(ws.conn, header); err != nil {
		return 0, nil, err
	}
	opcode = header[0] & 0x0f
	masked := header[1]&0x80 != 0
	length := int64(header[1] & 0x7f)

	switch length {
	case 126:
		ext := make([]byte, 2)
		if _, err = io.ReadFull(ws.conn, ext); err != nil {
			return 0, nil, err
		}
		length = int64(ext[0])<<8 | int64(ext[1])
	case 127:
		ext := make([]byte, 8)
		if _, err = io.ReadFull(ws.conn, ext); err != nil {
			return 0, nil, err
		}
		length = 0
		for i := 0; i < 8; i++ {
			length = length<<8 | int64(ext[i])
		}
	}

	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(ws.conn, mask[:]); err != nil {
			return 0, nil, err
		}
	}

	if length > 1<<20 {
		return 0, nil, fmt.Errorf("ws frame too large: %d", length)
	}

	payload = make([]byte, length)
	if _, err = io.ReadFull(ws.conn, payload); err != nil {
		return 0, nil, err
	}

	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}

	return opcode, payload, nil
}

type wsFilterUpdate struct {
	EntityType string `json:"entity_type"`
	QueueID    string `json:"queue_id"`
	Severity   string `json:"severity"`
}

// ServeHTTP handles WebSocket upgrade and streams events to the client.
func (h *WebSocketHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Reject unauthenticated clients when auth is enabled
	if h.authEnabled && apimiddleware.GetAPIKey(r.Context()) == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	// Validate Origin header for WebSocket upgrades.
	// Unlike regular CORS, Origin validation must never be skipped for
	// WebSocket connections to prevent cross-site WebSocket hijacking.
	origin := r.Header.Get("Origin")
	if origin != "" {
		if _, ok := h.allowedOrigins[origin]; !ok && !h.allowAllOrigins {
			writeError(w, http.StatusForbidden, "origin not allowed")
			return
		}
		if h.allowAllOrigins {
			slog.Warn("WebSocket connection accepted with wildcard origin policy", "origin", origin, "remote_addr", r.RemoteAddr)
		}
	}

	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		writeError(w, http.StatusBadRequest, "expected websocket upgrade")
		return
	}

	// Per-IP connection limit
	clientIP := extractIP(r)
	h.ipConnsMu.Lock()
	if h.ipConns[clientIP] >= maxWSConnectionsPerIP {
		h.ipConnsMu.Unlock()
		writeError(w, http.StatusTooManyRequests, "too many WebSocket connections from this IP")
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

	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		writeError(w, http.StatusBadRequest, "missing Sec-WebSocket-Key")
		return
	}

	// Compute accept key
	h1 := sha1.New()
	h1.Write([]byte(key + wsGUID))
	acceptKey := base64.StdEncoding.EncodeToString(h1.Sum(nil))

	hj, ok := w.(http.Hijacker)
	if !ok {
		writeError(w, http.StatusInternalServerError, "websocket not supported")
		return
	}

	conn, bufrw, err := hj.Hijack()
	if err != nil {
		slog.Error("ws: hijack failed", "error", err)
		writeError(w, http.StatusInternalServerError, "websocket upgrade failed")
		return
	}
	defer conn.Close()

	// Send upgrade response
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + acceptKey + "\r\n\r\n"
	bufrw.WriteString(resp)
	bufrw.Flush()

	ws := &wsConn{conn: conn}

	// Initial filters from query params
	entityType := r.URL.Query().Get("entity_type")
	queueID := r.URL.Query().Get("queue_id")
	severity := r.URL.Query().Get("severity")

	var filterMu sync.RWMutex

	sub := h.bus.Subscribe()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	callerWsID := callerWorkspaceID(ctx)

	// Reader goroutine: handles filter updates and control frames
	go func() {
		defer cancel()
		for {
			opcode, payload, err := ws.readFrame()
			if err != nil {
				slog.Debug("ws: reader closed", "error", err)
				return
			}
			switch opcode {
			case wsOpClose:
				ws.writeFrame(wsOpClose, nil)
				return
			case wsOpPing:
				ws.writeFrame(wsOpPong, payload)
			case wsOpText:
				var update wsFilterUpdate
				if json.Unmarshal(payload, &update) == nil {
					filterMu.Lock()
					entityType = update.EntityType
					queueID = update.QueueID
					severity = update.Severity
					filterMu.Unlock()

					ack, err := json.Marshal(map[string]string{
						"type":   "filter_updated",
						"status": "ok",
					})
					if err != nil {
						slog.Error("ws: failed to marshal filter ack", "error", err)
						continue
					}
					ws.writeFrame(wsOpText, ack)
				}
			}
		}
	}()

	// Send connected message
	connected, err := json.Marshal(map[string]string{"type": "connected", "status": "ok"})
	if err != nil {
		slog.Error("ws: failed to marshal connected message", "error", err)
		return
	}
	if err := ws.writeFrame(wsOpText, connected); err != nil {
		return
	}

	ping := time.NewTicker(wsPingInterval)
	defer ping.Stop()

	for {
		select {
		case <-ctx.Done():
			ws.writeFrame(wsOpClose, nil)
			return
		case <-ping.C:
			if err := ws.writeFrame(wsOpPing, nil); err != nil {
				return
			}
		case envelope, ok := <-sub:
			if !ok {
				return
			}
			filterMu.RLock()
			et, qi, sv := entityType, queueID, severity
			filterMu.RUnlock()

			// Workspace isolation: skip events from other workspaces
			if callerWsID != "" && envelope.WorkspaceID != "" && envelope.WorkspaceID != callerWsID {
				continue
			}

			if !matchesFilter(envelope, et, qi, sv) {
				continue
			}

			data, err := json.Marshal(wsEvent{
				Type:       "event",
				EventID:    envelope.EventID,
				EntityType: envelope.EntityType,
				EntityID:   envelope.EntityID,
				EventType:  envelope.EventType,
				OccurredAt: envelope.OccurredAt,
				Data:       envelope.SourceMetadata,
			})
			if err != nil {
				slog.Error("ws: marshal event", "error", err)
				continue
			}
			if err := ws.writeFrame(wsOpText, data); err != nil {
				return
			}
		}
	}
}

type wsEvent struct {
	Type       string                 `json:"type"`
	EventID    string                 `json:"event_id"`
	EntityType string                 `json:"entity_type"`
	EntityID   string                 `json:"entity_id"`
	EventType  string                 `json:"event_type"`
	OccurredAt time.Time              `json:"occurred_at"`
	Data       map[string]interface{} `json:"data,omitempty"`
}

// matchesWSFilter checks if an envelope matches the current WebSocket filters.
// Reuses the same logic as SSE for consistency.
func matchesWSFilter(envelope domain.Envelope, entityType, queueID, severity string) bool {
	return matchesFilter(envelope, entityType, queueID, severity)
}
