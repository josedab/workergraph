package tenant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

// Middleware extracts workspace_id from JWT claims, API key scope, or header
// and injects it into the request context.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		workspaceID := extractWorkspaceID(r)
		if workspaceID == "" {
			workspaceID = "default"
		}
		ctx := WithWorkspace(r.Context(), workspaceID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// EnforcementMiddleware checks that the workspace exists and is not suspended.
// It requires a WorkspaceStore to validate against.
func EnforcementMiddleware(store *WorkspaceStore, skipPaths ...string) func(http.Handler) http.Handler {
	skip := make(map[string]struct{}, len(skipPaths))
	for _, p := range skipPaths {
		skip[p] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := skip[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}
			wsID, err := FromContext(r.Context())
			if err != nil || wsID == "" || wsID == "default" {
				next.ServeHTTP(w, r)
				return
			}
			ws, err := store.Get(wsID)
			if err != nil {
				http.Error(w, `{"error":"workspace not found"}`, http.StatusForbidden)
				return
			}
			if ws.Suspended {
				http.Error(w, `{"error":"workspace suspended"}`, http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Role represents a workspace member's role for RBAC.
type Role string

const (
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"
)

// RolePermissions defines which HTTP methods each role can access.
var RolePermissions = map[Role][]string{
	RoleAdmin:    {"GET", "POST", "PUT", "PATCH", "DELETE"},
	RoleOperator: {"GET", "POST", "PUT", "PATCH"},
	RoleViewer:   {"GET"},
}

// HasPermission checks if a role has permission for the given HTTP method.
func HasPermission(role Role, method string) bool {
	methods, ok := RolePermissions[role]
	if !ok {
		return false
	}
	for _, m := range methods {
		if strings.EqualFold(m, method) {
			return true
		}
	}
	return false
}

type roleCtxKey struct{}

// WithRole returns a context with the user role set.
func WithRole(ctx context.Context, role Role) context.Context {
	return context.WithValue(ctx, roleCtxKey{}, role)
}

// RoleFromContext extracts the role from context, defaults to viewer.
func RoleFromContext(ctx context.Context) Role {
	v, ok := ctx.Value(roleCtxKey{}).(Role)
	if !ok || v == "" {
		return RoleViewer
	}
	return v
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
		// In production, decode JWT and extract workspace_id claim
		// For now, accept workspace from dedicated header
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
