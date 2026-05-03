// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/tenant"
)

// OIDCMiddleware extracts JWT tokens from Authorization headers,
// validates them, and sets workspace/role in context.
func OIDCMiddleware(mgr *OIDCManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				next.ServeHTTP(w, r)
				return
			}

			token := strings.TrimPrefix(authHeader, "Bearer ")
			// Skip API keys (they start with "wg_")
			if strings.HasPrefix(token, "wg_") {
				next.ServeHTTP(w, r)
				return
			}

			claims, err := mgr.ValidateToken(r.Context(), token)
			if err != nil {
				slog.Error("oidc: token validation failed", "error", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
				return
			}

			// Set workspace and role in context
			ctx := r.Context()
			if claims.WorkspaceID != "" {
				// Use the workspace from JWT claims
				r.Header.Set("X-Workspace-ID", claims.WorkspaceID)
			}

			// Map OIDC role to domain role
			role := domain.RoleViewer
			switch strings.ToLower(claims.Role) {
			case "admin":
				role = domain.RoleAdmin
			case "operator":
				role = domain.RoleOperator
			}
			ctx = tenant.WithRole(ctx, tenant.Role(role))

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SSOHandler provides HTTP handlers for SSO flow.
type SSOHandler struct {
	mgr *OIDCManager
}

// NewSSOHandler creates SSO HTTP handlers.
func NewSSOHandler(mgr *OIDCManager) *SSOHandler {
	return &SSOHandler{mgr: mgr}
}

// HandleLogin initiates the SSO login flow.
func (h *SSOHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		http.Error(w, `{"error":"provider parameter required"}`, http.StatusBadRequest)
		return
	}

	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	state := hex.EncodeToString(stateBytes)
	url, err := h.mgr.AuthorizationURL(provider, state)
	if err != nil {
		slog.Error("oidc: authorization URL generation failed", "error", err)
		http.Error(w, `{"error":"failed to generate login URL"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"redirect_url": url,
		"state":        state,
	})
}

// HandleCallback processes the SSO callback.
func (h *SSOHandler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	code := r.URL.Query().Get("code")

	if provider == "" || code == "" {
		http.Error(w, `{"error":"provider and code parameters required"}`, http.StatusBadRequest)
		return
	}

	claims, err := h.mgr.ExchangeCode(r.Context(), provider, code)
	if err != nil {
		slog.Error("oidc: code exchange failed", "error", err)
		http.Error(w, `{"error":"authentication failed"}`, http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"email":        claims.Email,
		"name":         claims.Name,
		"workspace_id": claims.WorkspaceID,
		"role":         claims.Role,
	})
}

// HandleProviders lists available SSO providers.
func (h *SSOHandler) HandleProviders(w http.ResponseWriter, r *http.Request) {
	providers := h.mgr.ListProviders()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"providers": providers,
	})
}
