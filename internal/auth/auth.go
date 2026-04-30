// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package auth provides API key management and role-based access control.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// APIKey represents a managed API key with role-based access.
type APIKey struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	KeyHash     string      `json:"-"`
	KeyPrefix   string      `json:"key_prefix"`
	Role        domain.Role `json:"role"`
	WorkspaceID string      `json:"workspace_id"`
	CreatedBy   string      `json:"created_by"`
	CreatedAt   time.Time   `json:"created_at"`
	ExpiresAt   time.Time   `json:"expires_at,omitempty"`
	LastUsedAt  time.Time   `json:"last_used_at,omitempty"`
	Revoked     bool        `json:"revoked"`
}

// RolePermissions maps roles to allowed HTTP method+path patterns.
var RolePermissions = map[domain.Role][]Permission{
	domain.RoleViewer: {
		{Method: "GET", PathPrefix: "/v1/queues"},
		{Method: "GET", PathPrefix: "/v1/jobs"},
		{Method: "GET", PathPrefix: "/v1/workers"},
		{Method: "GET", PathPrefix: "/v1/incidents"},
		{Method: "GET", PathPrefix: "/v1/policies"},
		{Method: "GET", PathPrefix: "/v1/slos"},
		{Method: "GET", PathPrefix: "/v1/deployments"},
		{Method: "GET", PathPrefix: "/v1/adapters/health"},
		{Method: "GET", PathPrefix: "/v1/snapshot"},
		{Method: "GET", PathPrefix: "/v1/query/suggestions"},
		{Method: "GET", PathPrefix: "/v1/playbooks/executions"},
		{Method: "GET", PathPrefix: "/v1/workspaces"},
		{Method: "GET", PathPrefix: "/v1/plugins"},
		{Method: "GET", PathPrefix: "/v1/marketplace"},
		{Method: "GET", PathPrefix: "/v1/rooms"},
		{Method: "GET", PathPrefix: "/v1/alerts"},
		{Method: "GET", PathPrefix: "/v1/fingerprints"},
		{Method: "GET", PathPrefix: "/v1/traces"},
		{Method: "GET", PathPrefix: "/v1/cost"},
		{Method: "GET", PathPrefix: "/v1/replay/sessions"},
		{Method: "GET", PathPrefix: "/v1/compliance/frameworks"},
		{Method: "GET", PathPrefix: "/v1/federation/mesh"},
		{Method: "GET", PathPrefix: "/v1/federation/health"},
		{Method: "GET", PathPrefix: "/v1/federation/incidents"},
		{Method: "GET", PathPrefix: "/v1/stream"},
		{Method: "GET", PathPrefix: "/v1/ws"},
		{Method: "GET", PathPrefix: "/v1/correlations"},
		{Method: "GET", PathPrefix: "/v1/api-keys"},
		{Method: "GET", PathPrefix: "/health"},
		{Method: "GET", PathPrefix: "/metrics"},
		{Method: "GET", PathPrefix: "/graphql"},
	},
	domain.RoleOperator: {
		{Method: "GET", PathPrefix: "/v1/"},
		{Method: "GET", PathPrefix: "/health"},
		{Method: "GET", PathPrefix: "/metrics"},
		{Method: "GET", PathPrefix: "/graphql"},
		{Method: "POST", PathPrefix: "/v1/remediations/"},
		{Method: "POST", PathPrefix: "/v1/graph/"},
		{Method: "POST", PathPrefix: "/graphql"},
		{Method: "POST", PathPrefix: "/v1/federation/clusters"},
		{Method: "POST", PathPrefix: "/v1/federation/snapshots"},
		{Method: "POST", PathPrefix: "/v1/federation/heartbeat"},
		{Method: "POST", PathPrefix: "/v1/federation/mesh"},
		{Method: "POST", PathPrefix: "/v1/playbooks"},
		{Method: "POST", PathPrefix: "/v1/slos"},
		{Method: "DELETE", PathPrefix: "/v1/slos"},
		{Method: "POST", PathPrefix: "/v1/incidents"},
		{Method: "POST", PathPrefix: "/v1/deployments"},
		{Method: "POST", PathPrefix: "/v1/query"},
		{Method: "POST", PathPrefix: "/v1/rooms"},
		{Method: "POST", PathPrefix: "/v1/alerts"},
		{Method: "POST", PathPrefix: "/v1/fingerprints/match"},
		{Method: "POST", PathPrefix: "/v1/replay/sessions"},
		{Method: "POST", PathPrefix: "/v1/compliance/reports"},
		{Method: "POST", PathPrefix: "/v1/adapters/register"},
		{Method: "POST", PathPrefix: "/v1/plugins"},
		{Method: "DELETE", PathPrefix: "/v1/plugins"},
		{Method: "DELETE", PathPrefix: "/v1/federation/mesh"},
		{Method: "POST", PathPrefix: "/v1/api-keys"},
		{Method: "DELETE", PathPrefix: "/v1/api-keys"},
	},
	domain.RoleAdmin: {
		{Method: "*", PathPrefix: "/"},
	},
}

// Permission defines an allowed method+path combination.
type Permission struct {
	Method     string
	PathPrefix string
}

// KeyStore provides in-memory API key storage. In production, this should
// be backed by the PostgreSQL store.
type KeyStore struct {
	mu   sync.RWMutex
	keys map[string]*APIKey // keyed by hash
}

// NewKeyStore creates a new in-memory key store.
func NewKeyStore() *KeyStore {
	return &KeyStore{keys: make(map[string]*APIKey)}
}

// CreateKey generates a new API key with the given name and role.
// Returns the raw key (shown only once) and the stored key metadata.
func (s *KeyStore) CreateKey(_ context.Context, name string, role domain.Role, workspaceID, createdBy string, expiresAt time.Time) (string, *APIKey, error) {
	if name == "" {
		return "", nil, fmt.Errorf("auth: key name is required")
	}
	if !role.Valid() || role == "" {
		return "", nil, fmt.Errorf("auth: invalid role %q", role)
	}

	rawKey, err := generateKey()
	if err != nil {
		return "", nil, fmt.Errorf("auth: generate key: %w", err)
	}

	hash := hashKey(rawKey)
	now := time.Now().UTC()

	key := &APIKey{
		ID:          fmt.Sprintf("key_%s", hash[:16]),
		Name:        name,
		KeyHash:     hash,
		KeyPrefix:   rawKey[:8] + "...",
		Role:        role,
		WorkspaceID: workspaceID,
		CreatedBy:   createdBy,
		CreatedAt:   now,
		ExpiresAt:   expiresAt,
	}

	s.mu.Lock()
	s.keys[hash] = key
	s.mu.Unlock()

	return rawKey, key, nil
}

// ValidateKey checks a raw API key and returns the associated key metadata.
func (s *KeyStore) ValidateKey(_ context.Context, rawKey string) (*APIKey, error) {
	hash := hashKey(rawKey)

	s.mu.RLock()
	key, ok := s.keys[hash]
	s.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("auth: invalid API key")
	}
	if key.Revoked {
		return nil, fmt.Errorf("auth: API key has been revoked")
	}
	if !key.ExpiresAt.IsZero() && time.Now().After(key.ExpiresAt) {
		return nil, fmt.Errorf("auth: API key has expired")
	}

	// Update last used (best-effort, no lock contention)
	s.mu.Lock()
	key.LastUsedAt = time.Now().UTC()
	s.mu.Unlock()

	return key, nil
}

// RevokeKey marks an API key as revoked.
func (s *KeyStore) RevokeKey(_ context.Context, keyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, key := range s.keys {
		if key.ID == keyID {
			key.Revoked = true
			return nil
		}
	}
	return fmt.Errorf("auth: key not found")
}

// ListKeys returns all API keys (without hashes).
func (s *KeyStore) ListKeys(_ context.Context) []*APIKey {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]*APIKey, 0, len(s.keys))
	for _, key := range s.keys {
		keys = append(keys, key)
	}
	return keys
}

// ListKeysByWorkspace returns API keys belonging to the given workspace.
func (s *KeyStore) ListKeysByWorkspace(_ context.Context, workspaceID string) []*APIKey {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]*APIKey, 0)
	for _, key := range s.keys {
		if key.WorkspaceID == workspaceID {
			keys = append(keys, key)
		}
	}
	return keys
}

// GetKeyByID returns the API key with the given ID, or nil if not found.
func (s *KeyStore) GetKeyByID(_ context.Context, keyID string) *APIKey {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, key := range s.keys {
		if key.ID == keyID {
			return key
		}
	}
	return nil
}

// CheckPermission verifies if a role has permission for the given method and path.
func CheckPermission(role domain.Role, method, path string) bool {
	perms, ok := RolePermissions[role]
	if !ok {
		return false
	}
	for _, perm := range perms {
		if (perm.Method == "*" || perm.Method == method) && hasPrefix(path, perm.PathPrefix) {
			return true
		}
	}
	return false
}

func hasPrefix(s, prefix string) bool {
	if len(s) < len(prefix) || s[:len(prefix)] != prefix {
		return false
	}
	// If prefix ends with '/' or is exactly '/', it's already a boundary
	if prefix[len(prefix)-1] == '/' {
		return true
	}
	// Ensure match ends at a path boundary
	return len(s) == len(prefix) || s[len(prefix)] == '/' || s[len(prefix)] == '?'
}

func generateKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "wg_" + hex.EncodeToString(b), nil
}

func hashKey(rawKey string) string {
	h := sha256.Sum256([]byte(rawKey))
	return hex.EncodeToString(h[:])
}
