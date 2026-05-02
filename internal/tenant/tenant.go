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

// QuotaConfig defines per-workspace resource limits.
type QuotaConfig struct {
	MaxEventsPerHour int `json:"max_events_per_hour" yaml:"max_events_per_hour"`
	MaxQueues        int `json:"max_queues" yaml:"max_queues"`
	MaxWorkers       int `json:"max_workers" yaml:"max_workers"`
	RateLimitRPS     int `json:"rate_limit_rps" yaml:"rate_limit_rps"`
}

// DefaultQuotas returns default quota configs per plan tier.
func DefaultQuotas() map[string]QuotaConfig {
	return map[string]QuotaConfig{
		"free":       {MaxEventsPerHour: 1000, MaxQueues: 3, MaxWorkers: 10, RateLimitRPS: 10},
		"pro":        {MaxEventsPerHour: 50000, MaxQueues: 50, MaxWorkers: 200, RateLimitRPS: 100},
		"enterprise": {MaxEventsPerHour: -1, MaxQueues: -1, MaxWorkers: -1, RateLimitRPS: 1000},
	}
}

// UsageMeter tracks per-workspace event counts for quota enforcement.
type UsageMeter struct {
	mu     sync.RWMutex
	counts map[string]*usageWindow
	quotas map[string]QuotaConfig
}

type usageWindow struct {
	count     int64
	windowEnd time.Time
}

// NewUsageMeter creates a new per-workspace usage meter.
func NewUsageMeter(quotas map[string]QuotaConfig) *UsageMeter {
	if quotas == nil {
		quotas = DefaultQuotas()
	}
	return &UsageMeter{
		counts: make(map[string]*usageWindow),
		quotas: quotas,
	}
}

// RecordEvent increments the event counter for a workspace and returns
// whether the workspace is within quota.
func (m *UsageMeter) RecordEvent(workspaceID, plan string) (bool, string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	quota, ok := m.quotas[plan]
	if !ok {
		quota = m.quotas["free"]
	}
	if quota.MaxEventsPerHour < 0 {
		return true, "unlimited"
	}

	now := time.Now().UTC()
	window, exists := m.counts[workspaceID]
	if !exists || now.After(window.windowEnd) {
		m.counts[workspaceID] = &usageWindow{count: 1, windowEnd: now.Add(time.Hour)}
		return true, fmt.Sprintf("1/%d events this hour", quota.MaxEventsPerHour)
	}

	window.count++
	if window.count > int64(quota.MaxEventsPerHour) {
		return false, fmt.Sprintf("quota exceeded: %d/%d events this hour", window.count, quota.MaxEventsPerHour)
	}
	return true, fmt.Sprintf("%d/%d events this hour", window.count, quota.MaxEventsPerHour)
}

// GetUsage returns current usage for a workspace.
func (m *UsageMeter) GetUsage(workspaceID string) (int64, time.Time) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	w, ok := m.counts[workspaceID]
	if !ok {
		return 0, time.Time{}
	}
	return w.count, w.windowEnd
}

// QuotaEnforcementMiddleware rejects requests when a workspace exceeds
// its configured event/rate limits. Requires tenant.Middleware to run first.
func QuotaEnforcementMiddleware(meter *UsageMeter, store *WorkspaceStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wsID, err := FromContext(r.Context())
			if err != nil || wsID == "" || wsID == "default" {
				next.ServeHTTP(w, r)
				return
			}

			ws, err := store.Get(wsID)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			// Only enforce on write operations
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
				allowed, msg := meter.RecordEvent(wsID, ws.Plan)
				if !allowed {
					http.Error(w, fmt.Sprintf(`{"error":"quota exceeded","details":"%s"}`, msg), http.StatusTooManyRequests)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RBACMiddleware validates that the user's role has permission for the
// requested HTTP method. Requires tenant.Middleware to set role in context.
func RBACMiddleware(skipPaths ...string) func(http.Handler) http.Handler {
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
			wsID, _ := FromContext(r.Context())
			if wsID == "" || wsID == "default" {
				next.ServeHTTP(w, r)
				return
			}
			role := RoleFromContext(r.Context())
			if !HasPermission(role, r.Method) {
				http.Error(w, fmt.Sprintf(`{"error":"forbidden","role":"%s","method":"%s"}`, role, r.Method), http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiter provides per-workspace request rate limiting using a token bucket.
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	quotas  map[string]QuotaConfig
}

type tokenBucket struct {
	tokens    float64
	maxTokens float64
	refillRPS float64
	lastFill  time.Time
}

// NewRateLimiter creates a per-workspace rate limiter.
func NewRateLimiter(quotas map[string]QuotaConfig) *RateLimiter {
	if quotas == nil {
		quotas = DefaultQuotas()
	}
	return &RateLimiter{
		buckets: make(map[string]*tokenBucket),
		quotas:  quotas,
	}
}

// Allow checks if a request from the given workspace is within rate limits.
func (rl *RateLimiter) Allow(workspaceID, plan string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	quota, ok := rl.quotas[plan]
	if !ok {
		quota = rl.quotas["free"]
	}
	if quota.RateLimitRPS <= 0 {
		return true
	}

	bucket, exists := rl.buckets[workspaceID]
	if !exists {
		bucket = &tokenBucket{
			tokens:    float64(quota.RateLimitRPS),
			maxTokens: float64(quota.RateLimitRPS),
			refillRPS: float64(quota.RateLimitRPS),
			lastFill:  time.Now(),
		}
		rl.buckets[workspaceID] = bucket
	}

	now := time.Now()
	elapsed := now.Sub(bucket.lastFill).Seconds()
	bucket.tokens += elapsed * bucket.refillRPS
	if bucket.tokens > bucket.maxTokens {
		bucket.tokens = bucket.maxTokens
	}
	bucket.lastFill = now

	if bucket.tokens < 1.0 {
		return false
	}
	bucket.tokens--
	return true
}

// RateLimitMiddleware enforces per-workspace rate limits on all requests.
func RateLimitMiddleware(limiter *RateLimiter, store *WorkspaceStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wsID, err := FromContext(r.Context())
			if err != nil || wsID == "" || wsID == "default" {
				next.ServeHTTP(w, r)
				return
			}
			ws, err := store.Get(wsID)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			if !limiter.Allow(wsID, ws.Plan) {
				w.Header().Set("Retry-After", "1")
				http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CrossTenantGuard rejects requests where the workspace in the URL path
// parameter doesn't match the authenticated workspace context.
func CrossTenantGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsID, _ := FromContext(r.Context())
		if wsID == "" || wsID == "default" {
			next.ServeHTTP(w, r)
			return
		}
		// Check query parameter for workspace_id mismatch
		if qws := r.URL.Query().Get("workspace_id"); qws != "" && qws != wsID {
			http.Error(w, `{"error":"cross-tenant access denied"}`, http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func base64Decode(s string) ([]byte, error) {
	return base64.URLEncoding.DecodeString(s)
}

func jsonUnmarshal(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}
