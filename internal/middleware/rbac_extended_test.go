// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

// --- RBAC Auth tests ---

func TestRBACAuth_RevokedKeyRejected(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, key, _ := ks.CreateKey(context.Background(), "test", domain.RoleAdmin, "ws-1", "test", time.Time{})
	ks.RevokeKey(context.Background(), key.ID)

	handler := RBACAuth(ks)(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked key, got %d", rec.Code)
	}
}

func TestRBACAuth_ExpiredKeyRejected(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, _, _ := ks.CreateKey(context.Background(), "test", domain.RoleAdmin, "ws-1", "test", time.Now().Add(-1*time.Hour))

	handler := RBACAuth(ks)(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired key, got %d", rec.Code)
	}
}

func TestRBACAuth_MissingKeyRejected(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	handler := RBACAuth(ks)(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing key, got %d", rec.Code)
	}
}

func TestRBACAuth_InvalidKeyRejected(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	handler := RBACAuth(ks)(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer wg_invalid_key_12345")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid key, got %d", rec.Code)
	}
}

func TestRBACAuth_ExemptPathsSkipAuth(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	handler := RBACAuth(ks, "/health", "/metrics")(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for exempt path, got %d", rec.Code)
	}
}

func TestRBACAuth_InsufficientPermissions(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, _, _ := ks.CreateKey(context.Background(), "viewer", domain.RoleViewer, "ws-1", "test", time.Time{})

	handler := RBACAuth(ks)(okHandler())

	// Viewer should not be able to POST
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for insufficient permissions, got %d", rec.Code)
	}
}

func TestRBACAuth_AdminFullAccess(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, _, _ := ks.CreateKey(context.Background(), "admin", domain.RoleAdmin, "ws-1", "test", time.Time{})

	handler := RBACAuth(ks)(okHandler())

	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(method, "/v1/anything", nil)
			req.Header.Set("Authorization", "Bearer "+rawKey)
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("admin %s should succeed, got %d", method, rec.Code)
			}
		})
	}
}

// --- Bearer token variant tests ---

func TestRBACAuth_BearerTokenVariants(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, _, _ := ks.CreateKey(context.Background(), "test", domain.RoleAdmin, "ws-1", "test", time.Time{})

	handler := RBACAuth(ks)(okHandler())

	tests := []struct {
		name       string
		authHeader string
		wantCode   int
	}{
		{"correct Bearer", "Bearer " + rawKey, http.StatusOK},
		{"X-API-Key header", "", http.StatusOK},           // will use X-API-Key
		{"no Bearer prefix", rawKey, http.StatusUnauthorized}, // missing "Bearer " prefix
		{"lowercase bearer", "bearer " + rawKey, http.StatusUnauthorized},
		{"extra space", "Bearer  " + rawKey, http.StatusUnauthorized},
		{"empty auth", "", http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
			if tt.name == "X-API-Key header" {
				req.Header.Set("X-API-Key", rawKey)
			} else if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Fatalf("expected %d, got %d", tt.wantCode, rec.Code)
			}
		})
	}
}

// --- Context helpers ---

func TestGetRole_EmptyContext(t *testing.T) {
	t.Parallel()
	role := GetRole(context.Background())
	if role != "" {
		t.Fatalf("expected empty role, got %q", role)
	}
}

func TestGetAPIKey_EmptyContext(t *testing.T) {
	t.Parallel()
	key := GetAPIKey(context.Background())
	if key != nil {
		t.Fatal("expected nil key")
	}
}

func TestRBACAuth_SetsContextValues(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	rawKey, _, _ := ks.CreateKey(context.Background(), "ctx-test", domain.RoleAdmin, "ws-1", "test", time.Time{})

	var gotKey *auth.APIKey
	innerHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = GetAPIKey(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	handler := RBACAuth(ks)(innerHandler)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	handler.ServeHTTP(rec, req)

	if gotKey == nil {
		t.Fatal("expected API key in context")
	}
	if gotKey.Name != "ctx-test" {
		t.Fatalf("expected ctx-test, got %s", gotKey.Name)
	}
}

func TestRBACAuth_WorkspaceScopeRequired(t *testing.T) {
	t.Parallel()
	ks := auth.NewKeyStore()
	// Create key without workspace
	rawKey, _, _ := ks.CreateKey(context.Background(), "no-ws", domain.RoleViewer, "", "test", time.Time{})

	handler := RBACAuth(ks)(okHandler())

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	req.Header.Set("Authorization", "Bearer "+rawKey)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unscoped non-admin key, got %d", rec.Code)
	}
}
