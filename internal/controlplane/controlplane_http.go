// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// HTTPHandler returns HTTP handlers for the control plane API.
func (cp *ControlPlane) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/plans", cp.handleListPlans)
	mux.HandleFunc("POST /v1/subscriptions", cp.requireAdmin(cp.handleCreateSubscription))
	mux.HandleFunc("GET /v1/subscriptions", cp.handleListSubscriptions)
	mux.HandleFunc("POST /v1/agent-tokens", cp.requireAdmin(cp.handleIssueAgentToken))
	mux.HandleFunc("DELETE /v1/agent-tokens", cp.requireAdmin(cp.handleRevokeAgentToken))
	mux.HandleFunc("GET /v1/agent-tokens", cp.handleListAgentTokens)
	mux.HandleFunc("GET /v1/usage", cp.handleCheckUsage)
	mux.HandleFunc("GET /v1/usage/details", cp.handleUsageDetails)
	mux.HandleFunc("GET /v1/oauth/login", cp.handleOAuthLogin)
	mux.HandleFunc("POST /v1/users", cp.requireAdmin(cp.handleCreateUser))
	mux.HandleFunc("GET /v1/users", cp.handleGetUser)
	mux.HandleFunc("POST /v1/provision", cp.requireAdmin(cp.handleProvisionWorkspace))
	return mux
}

// requireAdmin wraps a handler to enforce admin-only access via RBAC context.
func (cp *ControlPlane) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := apimiddleware.GetAPIKey(r.Context())
		// When no API key context is present (auth disabled or unauthenticated),
		// deny access to admin-only endpoints as a defense-in-depth measure.
		if key == nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin access required"})
			return
		}
		if key.Role != domain.RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin access required"})
			return
		}
		next(w, r)
	}
}

func (cp *ControlPlane) handleListPlans(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"data": cp.ListPlans()})
}

func (cp *ControlPlane) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		PlanID      string `json:"plan_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	sub, err := cp.CreateSubscription(req.WorkspaceID, req.PlanID)
	if err != nil {
		slog.Error("controlplane: create subscription failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to create subscription"})
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (cp *ControlPlane) handleIssueAgentToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		Name        string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	token, err := cp.IssueAgentToken(req.WorkspaceID, req.Name)
	if err != nil {
		slog.Error("controlplane: issue agent token failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to issue agent token"})
		return
	}
	writeJSON(w, http.StatusCreated, token)
}

func (cp *ControlPlane) handleCheckUsage(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace_id required"})
		return
	}
	// Enforce workspace scope from API key
	if key := apimiddleware.GetAPIKey(r.Context()); key != nil && key.WorkspaceID != "" && key.WorkspaceID != wsID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "workspace mismatch"})
		return
	}
	ok, msg := cp.CheckUsage(wsID)
	writeJSON(w, http.StatusOK, map[string]any{"allowed": ok, "message": msg})
}

func (cp *ControlPlane) handleOAuthLogin(w http.ResponseWriter, r *http.Request) {
	provider := OAuthProvider(r.URL.Query().Get("provider"))
	if provider == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider required"})
		return
	}
	url, err := cp.OAuthLoginURL(r.Context(), provider)
	if err != nil {
		slog.Error("controlplane: OAuth login URL failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to generate login URL"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"login_url": url})
}

func (cp *ControlPlane) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Email       string `json:"email"`
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		WorkspaceID string `json:"workspace_id"`
		Role        string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.Email == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email required"})
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	user := User{
		Email:       req.Email,
		Name:        req.Name,
		Provider:    req.Provider,
		WorkspaceID: req.WorkspaceID,
		Role:        req.Role,
	}
	if err := cp.CreateUser(user); err != nil {
		slog.Error("controlplane: create user failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create user"})
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (cp *ControlPlane) handleGetUser(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id required"})
		return
	}
	user, err := cp.GetUser(userID)
	if err != nil {
		slog.Error("controlplane: get user failed", "error", err, "user_id", userID)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}
	// Enforce workspace isolation: non-admin callers can only view users in their workspace
	if key := apimiddleware.GetAPIKey(r.Context()); key != nil && key.WorkspaceID != "" && key.Role != domain.RoleAdmin {
		if user.WorkspaceID != key.WorkspaceID {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": user})
}

func (cp *ControlPlane) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	// Enforce workspace scope from API key when present
	if key := apimiddleware.GetAPIKey(r.Context()); key != nil && key.WorkspaceID != "" {
		wsID = key.WorkspaceID
	}
	cp.mu.RLock()
	var subs []Subscription
	for _, sub := range cp.subscriptions {
		if wsID == "" || sub.WorkspaceID == wsID {
			subs = append(subs, sub)
		}
	}
	cp.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"data": subs})
}

func (cp *ControlPlane) handleRevokeAgentToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	cp.mu.Lock()
	_, exists := cp.agentTokens[req.Token]
	if exists {
		delete(cp.agentTokens, req.Token)
	}
	cp.mu.Unlock()
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "token not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (cp *ControlPlane) handleListAgentTokens(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace_id is required"})
		return
	}
	// Non-admin callers can only list tokens for their own workspace
	if key := apimiddleware.GetAPIKey(r.Context()); key != nil && key.WorkspaceID != "" {
		if key.Role != domain.RoleAdmin && key.WorkspaceID != wsID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied: workspace mismatch"})
			return
		}
	}
	cp.mu.RLock()
	var tokens []AgentToken
	for _, t := range cp.agentTokens {
		if t.WorkspaceID == wsID {
			// Mask token for listing
			masked := t
			if len(masked.Token) > 8 {
				masked.Token = masked.Token[:8] + "..."
			}
			tokens = append(tokens, masked)
		}
	}
	cp.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"data": tokens})
}

func (cp *ControlPlane) handleUsageDetails(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace_id required"})
		return
	}
	cp.mu.RLock()
	defer cp.mu.RUnlock()

	for _, sub := range cp.subscriptions {
		if sub.WorkspaceID == wsID && sub.Status == "active" {
			plan, ok := cp.plans[sub.PlanID]
			if !ok {
				continue
			}
			usagePct := 0.0
			if plan.EventsPerMonth > 0 {
				usagePct = float64(sub.EventsUsed) / float64(plan.EventsPerMonth) * 100
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"workspace_id":     wsID,
				"plan":             plan,
				"events_used":      sub.EventsUsed,
				"events_limit":     plan.EventsPerMonth,
				"usage_percentage": usagePct,
				"period_end":       sub.CurrentPeriodEnd,
				"status":           sub.Status,
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": wsID,
		"plan":         "free",
		"events_used":  0,
		"events_limit": 10000,
		"status":       "no_subscription",
	})
}

func (cp *ControlPlane) handleProvisionWorkspace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req ProvisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	result, err := cp.ProvisionWorkspace(req)
	if err != nil {
		slog.Error("controlplane: provision workspace failed", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to provision workspace"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": result})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	buf, err := json.Marshal(data)
	if err != nil {
		slog.Error("controlplane: failed to encode response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	w.Write(buf)
}
