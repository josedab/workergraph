package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/middleware"
)

func TestRBACAuth(t *testing.T) {
	keyStore := auth.NewKeyStore()
	rawKey, _, err := keyStore.CreateKey(context.Background(), "test-key", domain.RoleViewer, "ws-1", "admin", time.Time{})
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	adminKey, _, err := keyStore.CreateKey(context.Background(), "admin-key", domain.RoleAdmin, "ws-1", "admin", time.Time{})
	if err != nil {
		t.Fatalf("create admin key: %v", err)
	}

	handler := middleware.RBACAuth(keyStore, "/health", "/metrics")(okHandler)

	t.Run("missing API key returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("got %d, want 401", rec.Code)
		}
	})

	t.Run("invalid API key returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
		req.Header.Set("X-API-Key", "invalid-key")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("got %d, want 401", rec.Code)
		}
	})

	t.Run("valid viewer key with GET passes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
		req.Header.Set("X-API-Key", rawKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("got %d, want 200", rec.Code)
		}
	})

	t.Run("viewer key with POST returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/remediations/plan", nil)
		req.Header.Set("X-API-Key", rawKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("got %d, want 403", rec.Code)
		}
	})

	t.Run("admin key with POST passes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/v1/remediations/plan", nil)
		req.Header.Set("X-API-Key", adminKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("got %d, want 200", rec.Code)
		}
	})

	t.Run("exempt path /health skips auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("got %d, want 200", rec.Code)
		}
	})

	t.Run("exempt path /metrics skips auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("got %d, want 200", rec.Code)
		}
	})

	t.Run("Bearer auth header works", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
		req.Header.Set("Authorization", "Bearer "+rawKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("got %d, want 200", rec.Code)
		}
	})

	t.Run("expired key returns 401", func(t *testing.T) {
		expiredKey, _, err := keyStore.CreateKey(context.Background(), "expired", domain.RoleAdmin, "ws-1", "admin", time.Now().Add(-time.Hour))
		if err != nil {
			t.Fatalf("create expired key: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
		req.Header.Set("X-API-Key", expiredKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("got %d, want 401", rec.Code)
		}
	})
}

func TestGetRole(t *testing.T) {
	t.Run("returns empty for empty context", func(t *testing.T) {
		if role := middleware.GetRole(context.Background()); role != "" {
			t.Errorf("got %q, want empty", role)
		}
	})
}
