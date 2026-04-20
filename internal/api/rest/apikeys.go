package rest

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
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
	keys := h.keyStore.ListKeys(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"data": keys})
}

// RevokeKey handles DELETE /v1/api-keys/{key_id}.
func (h *APIKeyHandler) RevokeKey(w http.ResponseWriter, r *http.Request) {
	keyID := chi.URLParam(r, "key_id")
	if keyID == "" {
		writeError(w, http.StatusBadRequest, "key_id is required")
		return
	}
	if err := h.keyStore.RevokeKey(r.Context(), keyID); err != nil {
		writeError(w, http.StatusNotFound, "key not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}
