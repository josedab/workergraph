// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// AgentConnection tracks a connected edge agent.
type AgentConnection struct {
	Token       string    `json:"token"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	ConnectedAt time.Time `json:"connected_at"`
	LastPushAt  time.Time `json:"last_push_at"`
	PushCount   int64     `json:"push_count"`
	Status      string    `json:"status"`
}

// AgentPushRequest is the payload sent by edge agents to the control plane.
type AgentPushRequest struct {
	AgentToken string            `json:"agent_token"`
	Version    string            `json:"version"`
	Envelopes  []domain.Envelope `json:"envelopes"`
	Metadata   AgentMetadata     `json:"metadata,omitempty"`
}

// AgentMetadata provides edge agent runtime info.
type AgentMetadata struct {
	Hostname    string `json:"hostname,omitempty"`
	Region      string `json:"region,omitempty"`
	AdapterName string `json:"adapter_name,omitempty"`
	QueueCount  int    `json:"queue_count,omitempty"`
	WorkerCount int    `json:"worker_count,omitempty"`
}

// AgentPushResponse acknowledges an agent push.
type AgentPushResponse struct {
	Accepted  int    `json:"accepted"`
	Rejected  int    `json:"rejected"`
	Message   string `json:"message,omitempty"`
	NextPush  int    `json:"next_push_seconds"`
}

// AgentHub manages connected edge agents and processes envelope pushes.
type AgentHub struct {
	mu          sync.RWMutex
	agents      map[string]*AgentConnection
	cp          *ControlPlane
	onEnvelope  func(domain.Envelope)
}

// NewAgentHub creates a new agent hub for the control plane.
func NewAgentHub(cp *ControlPlane, onEnvelope func(domain.Envelope)) *AgentHub {
	return &AgentHub{
		agents:     make(map[string]*AgentConnection),
		cp:         cp,
		onEnvelope: onEnvelope,
	}
}

// HandlePush processes an agent push request: validates token, checks usage,
// and forwards envelopes to the event bus.
func (h *AgentHub) HandlePush(ctx context.Context, req AgentPushRequest) (*AgentPushResponse, error) {
	// Validate agent token
	token, err := h.cp.ValidateAgentToken(req.AgentToken)
	if err != nil {
		return nil, fmt.Errorf("invalid agent token: %w", err)
	}

	// Check workspace usage quota
	allowed, msg := h.cp.CheckUsage(token.WorkspaceID)
	if !allowed {
		return &AgentPushResponse{
			Accepted: 0,
			Rejected: len(req.Envelopes),
			Message:  msg,
			NextPush: 60,
		}, nil
	}

	// Register/update agent connection
	h.mu.Lock()
	conn, exists := h.agents[req.AgentToken]
	if !exists {
		conn = &AgentConnection{
			Token:       req.AgentToken,
			WorkspaceID: token.WorkspaceID,
			Name:        token.Name,
			Version:     req.Version,
			ConnectedAt: time.Now().UTC(),
			Status:      "connected",
		}
		h.agents[req.AgentToken] = conn
		slog.Info("agent connected", "workspace", token.WorkspaceID, "name", token.Name)
	}
	conn.LastPushAt = time.Now().UTC()
	conn.PushCount += int64(len(req.Envelopes))
	conn.Version = req.Version
	h.mu.Unlock()

	// Process envelopes
	accepted := 0
	for _, env := range req.Envelopes {
		// Enforce workspace isolation: stamp workspace ID from token
		env.WorkspaceID = token.WorkspaceID
		if h.onEnvelope != nil {
			h.onEnvelope(env)
		}
		h.cp.RecordEvent(token.WorkspaceID)
		accepted++
	}

	return &AgentPushResponse{
		Accepted: accepted,
		Rejected: len(req.Envelopes) - accepted,
		Message:  "ok",
		NextPush: 15,
	}, nil
}

// ListConnections returns all active agent connections.
func (h *AgentHub) ListConnections() []AgentConnection {
	h.mu.RLock()
	defer h.mu.RUnlock()
	result := make([]AgentConnection, 0, len(h.agents))
	for _, conn := range h.agents {
		result = append(result, *conn)
	}
	return result
}

// DisconnectStale marks agents as disconnected if no push in the timeout period.
func (h *AgentHub) DisconnectStale(timeout time.Duration) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().UTC().Add(-timeout)
	count := 0
	for token, conn := range h.agents {
		if conn.LastPushAt.Before(cutoff) {
			conn.Status = "disconnected"
			delete(h.agents, token)
			count++
		}
	}
	return count
}

// HTTPHandler returns HTTP handlers for the agent push API.
func (h *AgentHub) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/agent/push", h.handlePush)
	mux.HandleFunc("POST /v1/agent/heartbeat", h.handleHeartbeat)
	mux.HandleFunc("GET /v1/agent/connections", h.handleListConnections)
	return mux
}

func (h *AgentHub) handlePush(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // 10MB limit

	var req AgentPushRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.AgentToken == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "agent_token required"})
		return
	}

	resp, err := h.HandlePush(r.Context(), req)
	if err != nil {
		slog.Error("agent push failed", "error", err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication failed"})
		return
	}
	writeJSON(w, http.StatusAccepted, resp)
}

func (h *AgentHub) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		AgentToken string        `json:"agent_token"`
		Metadata   AgentMetadata `json:"metadata"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}

	token, err := h.cp.ValidateAgentToken(req.AgentToken)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
		return
	}

	h.mu.Lock()
	if conn, ok := h.agents[req.AgentToken]; ok {
		conn.LastPushAt = time.Now().UTC()
	} else {
		h.agents[req.AgentToken] = &AgentConnection{
			Token:       req.AgentToken,
			WorkspaceID: token.WorkspaceID,
			Name:        token.Name,
			ConnectedAt: time.Now().UTC(),
			LastPushAt:  time.Now().UTC(),
			Status:      "connected",
		}
	}
	h.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *AgentHub) handleListConnections(w http.ResponseWriter, r *http.Request) {
	// Require authentication: either a valid agent token or an API key via RBAC middleware
	var callerWsID string
	token := r.Header.Get("X-Agent-Token")
	if token != "" {
		agentToken, err := h.cp.ValidateAgentToken(token)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
			return
		}
		callerWsID = agentToken.WorkspaceID
	} else if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil {
		callerWsID = apiKey.WorkspaceID
	} else {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	connections := h.ListConnections()
	if callerWsID != "" {
		filtered := make([]AgentConnection, 0, len(connections))
		for _, conn := range connections {
			if conn.WorkspaceID == callerWsID {
				filtered = append(filtered, conn)
			}
		}
		connections = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": connections})
}

// OnboardingFlow provides the onboarding sequence for new users.
type OnboardingFlow struct {
	cp *ControlPlane
}

// NewOnboardingFlow creates a new onboarding flow.
func NewOnboardingFlow(cp *ControlPlane) *OnboardingFlow {
	return &OnboardingFlow{cp: cp}
}

// Onboard processes the complete onboarding: provision workspace, create
// subscription, issue agent token, and return install instructions.
func (o *OnboardingFlow) Onboard(req ProvisionRequest) (*OnboardingResult, error) {
	result, err := o.cp.ProvisionWorkspace(req)
	if err != nil {
		return nil, err
	}
	return &OnboardingResult{
		Provision:    result,
		InstallCmd:   fmt.Sprintf("curl -sSL https://install.workergraph.io | sh -s -- --token %s", result.AgentToken.Token),
		DashboardURL: fmt.Sprintf("https://app.workergraph.io/%s", result.WorkspaceID),
		DocsURL:      "https://docs.workergraph.io/quickstart",
	}, nil
}

// OnboardingResult contains everything needed to get started.
type OnboardingResult struct {
	Provision    *ProvisionResult `json:"provision"`
	InstallCmd   string           `json:"install_cmd"`
	DashboardURL string           `json:"dashboard_url"`
	DocsURL      string           `json:"docs_url"`
}
