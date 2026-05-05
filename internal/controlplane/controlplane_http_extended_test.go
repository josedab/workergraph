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

func withViewerKey(r *http.Request, wsID string) *http.Request {
	key := &auth.APIKey{ID: "test-viewer", Role: domain.RoleViewer, WorkspaceID: wsID}
	ctx := context.WithValue(r.Context(), apimiddleware.APIKeyContextKey, key)
	return r.WithContext(ctx)
}

// --- handleCreateSubscription tests ---

func TestHTTPHandler_CreateSubscription_WithoutAdminRole(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{"workspace_id": "ws-1", "plan_id": "pro"})
	rec := httptest.NewRecorder()
	req := withViewerKey(httptest.NewRequest(http.MethodPost, "/v1/subscriptions", bytes.NewReader(body)), "ws-1")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func TestHTTPHandler_CreateSubscription_NoAuth(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{"workspace_id": "ws-1", "plan_id": "pro"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions", bytes.NewReader(body))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403 (no auth context)", rec.Code)
	}
}

// --- handleRevokeAgentToken tests ---

func TestHTTPHandler_RevokeAgentToken_Success(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	// Issue a token first
	token, _ := cp.IssueAgentToken("ws-1", "agent-revoke")

	body, _ := json.Marshal(map[string]string{"token": token.Token})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodDelete, "/v1/agent-tokens", bytes.NewReader(body)))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["status"] != "revoked" {
		t.Errorf("expected status=revoked, got %q", resp["status"])
	}
}

func TestHTTPHandler_RevokeAgentToken_NotFound(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{"token": "nonexistent-token"})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodDelete, "/v1/agent-tokens", bytes.NewReader(body)))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}

func TestHTTPHandler_RevokeAgentToken_InvalidBody(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodDelete, "/v1/agent-tokens", bytes.NewReader([]byte("invalid"))))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

// --- handleListAgentTokens tests ---

func TestHTTPHandler_ListAgentTokens_Masking(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	cp.IssueAgentToken("ws-1", "agent-1")
	cp.IssueAgentToken("ws-1", "agent-2")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/agent-tokens?workspace_id=ws-1", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Data []AgentToken `json:"data"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	for _, token := range resp.Data {
		if len(token.Token) > 12 && token.Token[len(token.Token)-3:] != "..." {
			t.Errorf("expected masked token, got %q", token.Token)
		}
	}
}

func TestHTTPHandler_ListAgentTokens_MissingWorkspaceID(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/agent-tokens", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

// --- handleCheckUsage workspace isolation ---

func TestHTTPHandler_CheckUsage_WorkspaceMismatch(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()
	cp.CreateSubscription("ws-1", "free")

	rec := httptest.NewRecorder()
	// Viewer key for ws-2 trying to access ws-1 usage
	req := withViewerKey(httptest.NewRequest(http.MethodGet, "/v1/usage?workspace_id=ws-1", nil), "ws-2")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403 for workspace mismatch", rec.Code)
	}
}

// --- handleProvisionWorkspace tests ---

func TestHTTPHandler_ProvisionWorkspace(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(ProvisionRequest{
		WorkspaceName: "test-workspace",
		OwnerEmail:    "admin@example.com",
		PlanID:        "pro",
	})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/provision", bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHTTPHandler_ProvisionWorkspace_InvalidBody(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/provision", bytes.NewReader([]byte("invalid"))))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

func TestHTTPHandler_ProvisionWorkspace_RequiresAdmin(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(ProvisionRequest{WorkspaceName: "ws"})
	rec := httptest.NewRecorder()
	req := withViewerKey(httptest.NewRequest(http.MethodPost, "/v1/provision", bytes.NewReader(body)), "ws-1")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

// --- handleGetUser tests ---

func TestHTTPHandler_GetUser_NotFound(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users?user_id=nonexistent", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}

func TestHTTPHandler_GetUser_MissingUserID(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

func TestHTTPHandler_GetUser_Found(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	cp.CreateUser(User{ID: "user-test1", Email: "test@example.com", Name: "Test User", WorkspaceID: "ws-1"})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users?user_id=user-test1", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHTTPHandler_GetUser_WorkspaceIsolation(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	cp.CreateUser(User{ID: "user-ws1", Email: "user@ws1.com", Name: "WS1 User", WorkspaceID: "ws-1"})

	rec := httptest.NewRecorder()
	// Viewer from ws-2 trying to view ws-1 user
	req := withViewerKey(httptest.NewRequest(http.MethodGet, "/v1/users?user_id=user-ws1", nil), "ws-2")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404 (workspace isolation)", rec.Code)
	}
}

// --- handleUsageDetails tests ---

func TestHTTPHandler_UsageDetails(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	cp.CreateSubscription("ws-1", "pro")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/usage/details?workspace_id=ws-1", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["workspace_id"] != "ws-1" {
		t.Errorf("expected workspace_id ws-1, got %v", resp["workspace_id"])
	}
	if resp["status"] != "active" {
		t.Errorf("expected status active, got %v", resp["status"])
	}
}

func TestHTTPHandler_UsageDetails_NoSubscription(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/usage/details?workspace_id=ws-nonexistent", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["status"] != "no_subscription" {
		t.Errorf("expected status no_subscription, got %v", resp["status"])
	}
}

func TestHTTPHandler_UsageDetails_MissingWorkspaceID(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/usage/details", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

// --- handleIssueAgentToken additional tests ---

func TestHTTPHandler_IssueAgentToken_InvalidBody(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/agent-tokens", bytes.NewReader([]byte("bad json"))))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

// --- handleListSubscriptions tests ---

func TestHTTPHandler_ListSubscriptions(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	cp.CreateSubscription("ws-1", "pro")
	cp.CreateSubscription("ws-2", "free")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/subscriptions?workspace_id=ws-1", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200", rec.Code)
	}

	var resp struct {
		Data []Subscription `json:"data"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Data) != 1 {
		t.Errorf("expected 1 subscription for ws-1, got %d", len(resp.Data))
	}
}

// --- handleCreateUser tests ---

func TestHTTPHandler_CreateUser(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{
		"email":        "new@example.com",
		"name":         "New User",
		"workspace_id": "ws-1",
	})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/users", bytes.NewReader(body)))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestHTTPHandler_CreateUser_MissingEmail(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	body, _ := json.Marshal(map[string]string{"name": "No Email"})
	rec := httptest.NewRecorder()
	req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/users", bytes.NewReader(body)))
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}
