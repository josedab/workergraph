// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package tenant provides multi-tenant workspace isolation via HTTP middleware.
package tenant

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ctxKey struct{}

// ErrNoWorkspace is returned when no workspace is found in context.
var ErrNoWorkspace = errors.New("tenant: no workspace in context")

// Workspace represents a tenant workspace.
type Workspace struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	OwnerEmail  string    `json:"owner_email"`
	Plan        string    `json:"plan"`
	CreatedAt   time.Time `json:"created_at"`
	Suspended   bool      `json:"suspended"`
	IsSuperAdmin bool     `json:"is_super_admin,omitempty"`
}

// Invitation represents a workspace invitation.
type Invitation struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// WorkspaceStore manages workspace persistence.
type WorkspaceStore struct {
	mu          sync.RWMutex
	workspaces  map[string]Workspace
	invitations map[string]Invitation
}

// NewWorkspaceStore creates a new in-memory workspace store.
func NewWorkspaceStore() *WorkspaceStore {
	return &WorkspaceStore{
		workspaces:  make(map[string]Workspace),
		invitations: make(map[string]Invitation),
	}
}

// Create creates a new workspace.
func (s *WorkspaceStore) Create(ws Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ws.ID == "" {
		ws.ID = newID("ws")
	}
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	if _, exists := s.workspaces[ws.ID]; exists {
		return fmt.Errorf("workspace %q already exists", ws.ID)
	}
	s.workspaces[ws.ID] = ws
	return nil
}

// Get retrieves a workspace by ID.
func (s *WorkspaceStore) Get(id string) (Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ws, ok := s.workspaces[id]
	if !ok {
		return Workspace{}, fmt.Errorf("workspace %q not found", id)
	}
	return ws, nil
}

// List returns all workspaces.
func (s *WorkspaceStore) List() []Workspace {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Workspace, 0, len(s.workspaces))
	for _, ws := range s.workspaces {
		result = append(result, ws)
	}
	return result
}

// CreateInvitation creates a workspace invitation.
func (s *WorkspaceStore) CreateInvitation(inv Invitation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inv.ID == "" {
		inv.ID = newID("inv")
	}
	if inv.CreatedAt.IsZero() {
		inv.CreatedAt = time.Now().UTC()
	}
	if inv.ExpiresAt.IsZero() {
		inv.ExpiresAt = inv.CreatedAt.Add(7 * 24 * time.Hour)
	}
	if inv.Status == "" {
		inv.Status = "pending"
	}
	s.invitations[inv.ID] = inv
	return nil
}

// ListInvitations returns invitations for a workspace.
func (s *WorkspaceStore) ListInvitations(workspaceID string) []Invitation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []Invitation
	for _, inv := range s.invitations {
		if inv.WorkspaceID == workspaceID {
			result = append(result, inv)
		}
	}
	return result
}

// WithWorkspace returns a context with the workspace ID set.
func WithWorkspace(ctx context.Context, workspaceID string) context.Context {
	return context.WithValue(ctx, ctxKey{}, workspaceID)
}

// FromContext extracts the workspace ID from context.
func FromContext(ctx context.Context) (string, error) {
	v, ok := ctx.Value(ctxKey{}).(string)
	if !ok || v == "" {
		return "", ErrNoWorkspace
	}
	return v, nil
}

func extractWorkspaceID(r *http.Request) string {
	// Check header first
	if ws := r.Header.Get("X-Workspace-ID"); ws != "" {
		return ws
	}
	// Check query parameter
	if ws := r.URL.Query().Get("workspace_id"); ws != "" {
		return ws
	}
	// Check JWT claims (Authorization header)
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		token := strings.TrimPrefix(authHeader, "Bearer ")
		if wsID := extractWorkspaceFromJWT(token); wsID != "" {
			return wsID
		}
	}
	// Check API key header for workspace scope
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		if wsID := extractWorkspaceFromAPIKey(apiKey); wsID != "" {
			return wsID
		}
	}
	return ""
}

// extractWorkspaceFromJWT decodes a JWT payload (without verification, as
// verification is done by upstream auth middleware) and extracts workspace_id.
func extractWorkspaceFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	// Base64 decode the payload (part 1)
	payload := parts[1]
	// Add padding if needed
	switch len(payload) % 4 {
	case 2:
		payload += "=="
	case 3:
		payload += "="
	}
	decoded, err := base64Decode(payload)
	if err != nil {
		return ""
	}
	// Simple JSON extraction of workspace_id
	var claims map[string]interface{}
	if err := jsonUnmarshal(decoded, &claims); err != nil {
		return ""
	}
	if ws, ok := claims["workspace_id"].(string); ok {
		return ws
	}
	if ws, ok := claims["wid"].(string); ok {
		return ws
	}
	return ""
}

// extractWorkspaceFromAPIKey extracts workspace from scoped API keys (format: ws_<id>.<key>).
func extractWorkspaceFromAPIKey(apiKey string) string {
	if strings.HasPrefix(apiKey, "ws_") {
		if idx := strings.Index(apiKey, "."); idx > 0 {
			return apiKey[3:idx]
		}
	}
	return ""
}

func newID(prefix string) string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buf))
}

func base64Decode(s string) ([]byte, error) {
	return base64.URLEncoding.DecodeString(s)
}

func jsonUnmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}
