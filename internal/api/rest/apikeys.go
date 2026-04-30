// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// APIKeyHandler manages API key CRUD operations.
type APIKeyHandler struct {
	keyStore *auth.KeyStore
}

// NewAPIKeyHandler creates a new API key handler.
func NewAPIKeyHandler(keyStore *auth.KeyStore) *APIKeyHandler {
	return &APIKeyHandler{keyStore: keyStore}
}

type createKeyRequest struct {
	Name        string      `json:"name"`
	Role        domain.Role `json:"role"`
	WorkspaceID string      `json:"workspace_id"`
	ExpiresIn   string      `json:"expires_in"`
}

type createKeyResponse struct {
	Key     string       `json:"key"`
	KeyInfo *auth.APIKey `json:"key_info"`
}

// CreateKey handles POST /v1/api-keys.
func (h *APIKeyHandler) CreateKey(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req createKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !req.Role.Valid() || req.Role == "" {
		writeError(w, http.StatusBadRequest, "valid role is required (viewer, operator, admin)")
		return
	}

	// Prevent privilege escalation: caller cannot create a key with higher privileges
	callerKey := apimiddleware.GetAPIKey(r.Context())
	if callerKey != nil && req.Role.Level() > callerKey.Role.Level() {
		writeError(w, http.StatusForbidden, "cannot create API key with higher privileges than your own")
		return
	}

	// Non-admin callers must create keys within their own workspace
	if callerKey != nil && callerKey.Role != domain.RoleAdmin && callerKey.WorkspaceID != "" {
		if req.WorkspaceID != callerKey.WorkspaceID {
			writeError(w, http.StatusForbidden, "cannot create API key for a different workspace")
			return
		}
	}

	var expiresAt time.Time
	if req.ExpiresIn != "" {
		d, err := time.ParseDuration(req.ExpiresIn)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid expires_in duration")
			return
		}
		expiresAt = time.Now().UTC().Add(d)
	}

	rawKey, keyInfo, err := h.keyStore.CreateKey(r.Context(), req.Name, req.Role, req.WorkspaceID, "api", expiresAt)
	if err != nil {
		slog.Error("api key creation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to create API key")
		return
	}

	writeJSON(w, http.StatusCreated, createKeyResponse{Key: rawKey, KeyInfo: keyInfo})
}

// ListKeys handles GET /v1/api-keys.
func (h *APIKeyHandler) ListKeys(w http.ResponseWriter, r *http.Request) {
	apiKey := apimiddleware.GetAPIKey(r.Context())
	wsID := callerWorkspaceID(r.Context())

	var keys []*auth.APIKey
	switch {
	case apiKey == nil:
		// No RBAC context (e.g. internal calls) — return all keys
		keys = h.keyStore.ListKeys(r.Context())
	case apiKey.Role == domain.RoleAdmin && wsID == "":
		keys = h.keyStore.ListKeys(r.Context())
	case wsID != "":
		keys = h.keyStore.ListKeysByWorkspace(r.Context(), wsID)
	default:
		keys = []*auth.APIKey{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": keys})
}

// RevokeKey handles DELETE /v1/api-keys/{key_id}.
func (h *APIKeyHandler) RevokeKey(w http.ResponseWriter, r *http.Request) {
	keyID := chi.URLParam(r, "key_id")
	if keyID == "" {
		writeError(w, http.StatusBadRequest, "key_id is required")
		return
	}

	// Verify the caller owns the target key
	wsID := callerWorkspaceID(r.Context())
	if wsID != "" {
		target := h.keyStore.GetKeyByID(r.Context(), keyID)
		if target == nil {
			writeError(w, http.StatusNotFound, "key not found")
			return
		}
		if target.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "cannot revoke key from another workspace")
			return
		}
	}

	if err := h.keyStore.RevokeKey(r.Context(), keyID); err != nil {
		writeError(w, http.StatusNotFound, "key not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}
