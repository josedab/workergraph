// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestCheckPermission_AdminAllowsAll(t *testing.T) {
	t.Parallel()
	methods := []string{"GET", "POST", "PUT", "DELETE", "PATCH"}
	paths := []string{"/v1/queues", "/v1/api-keys/x", "/v1/anything", "/health"}
	for _, m := range methods {
		for _, p := range paths {
			if !CheckPermission(domain.RoleAdmin, m, p) {
				t.Errorf("admin should be allowed %s %s", m, p)
			}
		}
	}
}

func TestCheckPermission_ViewerDeniedPostDelete(t *testing.T) {
	t.Parallel()
	denied := []struct {
		method, path string
	}{
		{"POST", "/v1/remediations/run"},
		{"DELETE", "/v1/api-keys/123"},
		{"POST", "/v1/incidents"},
		{"DELETE", "/v1/queues/q1"},
		{"PUT", "/v1/policies/p1"},
	}
	for _, d := range denied {
		if CheckPermission(domain.RoleViewer, d.method, d.path) {
			t.Errorf("viewer should be denied %s %s", d.method, d.path)
		}
	}
}

func TestCheckPermission_OperatorScopedAccess(t *testing.T) {
	t.Parallel()
	allowed := []struct {
		method, path string
	}{
		{"GET", "/v1/queues"},
		{"POST", "/v1/remediations/run"},
		{"POST", "/v1/graph/query"},
		{"POST", "/v1/api-keys"},
		{"DELETE", "/v1/api-keys/x"},
	}
	for _, a := range allowed {
		if !CheckPermission(domain.RoleOperator, a.method, a.path) {
			t.Errorf("operator should be allowed %s %s", a.method, a.path)
		}
	}

	// Operator should not be able to do arbitrary DELETE on non-allowed paths
	if CheckPermission(domain.RoleOperator, "DELETE", "/v1/queues/q1") {
		t.Error("operator should not DELETE /v1/queues/q1")
	}
}

func TestCheckPermission_UnknownRoleDenied(t *testing.T) {
	t.Parallel()
	if CheckPermission(domain.Role("hacker"), "GET", "/v1/queues") {
		t.Error("unknown role should be denied")
	}
	if CheckPermission(domain.Role(""), "GET", "/health") {
		t.Error("empty role should be denied")
	}
}

func TestListKeysByWorkspace_MatchingWorkspace(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := NewKeyStore()

	store.CreateKey(ctx, "k1", domain.RoleViewer, "ws-alpha", "admin", time.Time{})
	store.CreateKey(ctx, "k2", domain.RoleOperator, "ws-alpha", "admin", time.Time{})
	store.CreateKey(ctx, "k3", domain.RoleAdmin, "ws-beta", "admin", time.Time{})

	keys := store.ListKeysByWorkspace(ctx, "ws-alpha")
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys for ws-alpha, got %d", len(keys))
	}
	for _, k := range keys {
		if k.WorkspaceID != "ws-alpha" {
			t.Errorf("expected workspace ws-alpha, got %s", k.WorkspaceID)
		}
	}
}

func TestListKeysByWorkspace_EmptyForUnknown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := NewKeyStore()
	store.CreateKey(ctx, "k1", domain.RoleViewer, "ws-1", "admin", time.Time{})

	keys := store.ListKeysByWorkspace(ctx, "ws-unknown")
	if len(keys) != 0 {
		t.Fatalf("expected 0 keys for unknown workspace, got %d", len(keys))
	}
}

func TestListKeysByWorkspace_CrossWorkspaceIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := NewKeyStore()

	store.CreateKey(ctx, "k1", domain.RoleViewer, "ws-a", "admin", time.Time{})
	store.CreateKey(ctx, "k2", domain.RoleViewer, "ws-b", "admin", time.Time{})

	keysA := store.ListKeysByWorkspace(ctx, "ws-a")
	keysB := store.ListKeysByWorkspace(ctx, "ws-b")

	if len(keysA) != 1 || len(keysB) != 1 {
		t.Fatalf("expected 1 key each, got ws-a=%d ws-b=%d", len(keysA), len(keysB))
	}
	if keysA[0].WorkspaceID == keysB[0].WorkspaceID {
		t.Error("keys should belong to different workspaces")
	}
}

func TestGetKeyByID_NilForNonExistent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := NewKeyStore()

	if k := store.GetKeyByID(ctx, "nonexistent-id"); k != nil {
		t.Error("expected nil for non-existent key ID")
	}
}

func TestGetKeyByID_CorrectKeyReturned(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := NewKeyStore()

	_, created, err := store.CreateKey(ctx, "my-key", domain.RoleOperator, "ws-1", "admin", time.Time{})
	if err != nil {
		t.Fatalf("create key: %v", err)
	}

	found := store.GetKeyByID(ctx, created.ID)
	if found == nil {
		t.Fatal("expected key to be found")
	}
	if found.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, found.ID)
	}
	if found.Name != "my-key" {
		t.Errorf("expected name my-key, got %s", found.Name)
	}
	if found.Role != domain.RoleOperator {
		t.Errorf("expected role operator, got %s", found.Role)
	}
}

func TestHashKey_Deterministic(t *testing.T) {
	t.Parallel()
	input := "wg_abc123def456"
	h1 := hashKey(input)
	h2 := hashKey(input)
	if h1 != h2 {
		t.Fatalf("hashKey not deterministic: %q != %q", h1, h2)
	}
}

func TestHashKey_DifferentInputsDifferentHashes(t *testing.T) {
	t.Parallel()
	h1 := hashKey("wg_input_one")
	h2 := hashKey("wg_input_two")
	if h1 == h2 {
		t.Fatal("different inputs should produce different hashes")
	}
}

func TestGenerateKey_Prefix(t *testing.T) {
	t.Parallel()
	key, err := generateKey()
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	if !strings.HasPrefix(key, "wg_") {
		t.Fatalf("expected wg_ prefix, got %q", key)
	}
}

func TestGenerateKey_SufficientEntropy(t *testing.T) {
	t.Parallel()
	keys := make(map[string]bool)
	for i := 0; i < 100; i++ {
		key, err := generateKey()
		if err != nil {
			t.Fatalf("generateKey: %v", err)
		}
		if keys[key] {
			t.Fatalf("duplicate key generated: %s", key)
		}
		keys[key] = true
		// 32 bytes = 64 hex chars + "wg_" prefix = 67 chars
		if len(key) != 67 {
			t.Fatalf("expected key length 67, got %d", len(key))
		}
	}
}
