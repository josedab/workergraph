// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

// withAdminKey injects an admin API key into the request context for tests.
func withAdminKey(r *http.Request) *http.Request {
	key := &auth.APIKey{ID: "test-admin", Role: domain.RoleAdmin}
	ctx := context.WithValue(r.Context(), apimiddleware.APIKeyContextKey, key)
	return r.WithContext(ctx)
}

func TestHTTPHandler_ListPlans(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/plans", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data []Plan `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Data) != 3 {
		t.Fatalf("got %d plans, want 3", len(resp.Data))
	}
}

func TestHTTPHandler_CreateSubscription(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	t.Run("valid subscription", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"workspace_id": "ws-1", "plan_id": "pro"})
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/subscriptions", bytes.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
		var sub Subscription
		if err := json.Unmarshal(rec.Body.Bytes(), &sub); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if sub.PlanID != "pro" || sub.Status != "active" {
			t.Fatalf("unexpected sub: %+v", sub)
		}
	})

	t.Run("invalid request body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/subscriptions", bytes.NewReader([]byte("not json"))))
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("unknown plan", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"workspace_id": "ws-1", "plan_id": "nonexistent"})
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/subscriptions", bytes.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestHTTPHandler_IssueAgentToken(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{"workspace_id": "ws-1", "name": "agent-1"})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/agent-tokens", bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var token AgentToken
	if err := json.Unmarshal(rec.Body.Bytes(), &token); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if token.WorkspaceID != "ws-1" || token.Token == "" {
		t.Fatalf("unexpected token: %+v", token)
	}
}

func TestHTTPHandler_CheckUsage(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()
	cp.CreateSubscription("ws-1", "free")

	t.Run("valid workspace", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/usage?workspace_id=ws-1", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if allowed, ok := resp["allowed"].(bool); !ok || !allowed {
			t.Fatalf("expected allowed=true, got %v", resp)
		}
	})

	t.Run("missing workspace_id", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/usage", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestHTTPHandler_OAuthLogin(t *testing.T) {
	cp := New([]OAuthConfig{
		{Provider: ProviderGitHub, ClientID: "test-id", RedirectURL: "http://localhost/callback"},
	})
	handler := cp.HTTPHandler()

	t.Run("valid provider", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/oauth/login?provider=github", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]string
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["login_url"] == "" {
			t.Fatal("expected non-empty login_url")
		}
	})

	t.Run("missing provider", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/oauth/login", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("unknown provider", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/oauth/login?provider=twitter", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}
