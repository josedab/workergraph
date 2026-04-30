// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestProvisionWorkspace_AtomicCreation(t *testing.T) {
	cp := New(nil)
	result, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "my-workspace",
		OwnerEmail:    "admin@example.com",
		PlanID:        "pro",
	})
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}
	if result.WorkspaceID == "" {
		t.Fatal("expected workspace ID")
	}
	if result.Subscription == nil || result.Subscription.PlanID != "pro" {
		t.Fatalf("expected pro subscription, got %+v", result.Subscription)
	}
	if result.AgentToken == nil || result.AgentToken.Token == "" {
		t.Fatal("expected agent token")
	}
	if result.AgentToken.WorkspaceID != result.WorkspaceID {
		t.Fatalf("token workspace mismatch: %s != %s", result.AgentToken.WorkspaceID, result.WorkspaceID)
	}
	if result.AgentToken.Name != "my-workspace-agent" {
		t.Fatalf("expected token name my-workspace-agent, got %s", result.AgentToken.Name)
	}

	// Verify user was created
	cp.mu.RLock()
	var found bool
	for _, u := range cp.users {
		if u.Email == "admin@example.com" && u.WorkspaceID == result.WorkspaceID && u.Role == "admin" {
			found = true
			break
		}
	}
	cp.mu.RUnlock()
	if !found {
		t.Fatal("owner user not created")
	}
}

func TestProvisionWorkspace_InvalidPlan(t *testing.T) {
	cp := New(nil)
	_, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "test",
		OwnerEmail:    "a@b.com",
		PlanID:        "nonexistent",
	})
	if err == nil {
		t.Fatal("expected error for invalid plan")
	}
}

func TestCheckUsage_UnlimitedPlan(t *testing.T) {
	cp := New(nil)
	cp.CreateSubscription("ws-ent", "enterprise")

	// Record many events
	for i := 0; i < 1000; i++ {
		cp.RecordEvent("ws-ent")
	}

	ok, msg := cp.CheckUsage("ws-ent")
	if !ok {
		t.Fatalf("expected unlimited plan to allow usage, msg: %s", msg)
	}
	if msg != "unlimited" {
		t.Fatalf("expected 'unlimited' message, got %q", msg)
	}
}

func TestCheckUsage_ExceedingLimits(t *testing.T) {
	cp := New(nil)
	cp.CreateSubscription("ws-free", "free")

	// Record events up to the free plan limit (10000)
	for i := 0; i < 10000; i++ {
		cp.RecordEvent("ws-free")
	}

	ok, msg := cp.CheckUsage("ws-free")
	if ok {
		t.Fatalf("expected usage blocked after exceeding limit, msg: %s", msg)
	}
	if !strings.Contains(msg, "limit reached") {
		t.Fatalf("expected 'limit reached' in message, got %q", msg)
	}
}

func TestCheckUsage_NoSubscription(t *testing.T) {
	cp := New(nil)
	ok, msg := cp.CheckUsage("ws-none")
	if !ok {
		t.Fatalf("expected free tier access, msg: %s", msg)
	}
	if !strings.Contains(msg, "no subscription") {
		t.Fatalf("expected 'no subscription' message, got %q", msg)
	}
}

func TestRecordEvent_Concurrent(t *testing.T) {
	cp := New(nil)
	cp.CreateSubscription("ws-race", "pro")

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cp.RecordEvent("ws-race")
		}()
	}
	wg.Wait()

	cp.mu.RLock()
	var count int64
	for _, sub := range cp.subscriptions {
		if sub.WorkspaceID == "ws-race" {
			count = sub.EventsUsed
		}
	}
	cp.mu.RUnlock()
	if count != 100 {
		t.Fatalf("expected 100 events recorded, got %d", count)
	}
}

func TestHandleListAgentTokens_Masking(t *testing.T) {
	cp := New(nil)
	token, _ := cp.IssueAgentToken("ws-1", "test-agent")

	handler := cp.HTTPHandler()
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

	if len(resp.Data) != 1 {
		t.Fatalf("expected 1 token, got %d", len(resp.Data))
	}
	maskedToken := resp.Data[0].Token
	if len(token.Token) > 8 {
		if !strings.HasSuffix(maskedToken, "...") {
			t.Fatalf("expected masked token to end with '...', got %q", maskedToken)
		}
		if len(maskedToken) != 11 { // 8 chars + "..."
			t.Fatalf("expected masked token length 11, got %d (%q)", len(maskedToken), maskedToken)
		}
	}
}

func TestHandleListAgentTokens_ShortToken(t *testing.T) {
	cp := New(nil)
	// Manually insert a short token
	cp.mu.Lock()
	cp.agentTokens["short"] = AgentToken{Token: "short", WorkspaceID: "ws-1", Name: "test"}
	cp.mu.Unlock()

	handler := cp.HTTPHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/agent-tokens?workspace_id=ws-1", nil)
	handler.ServeHTTP(rec, req)

	var resp struct {
		Data []AgentToken `json:"data"`
	}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	if len(resp.Data) != 1 {
		t.Fatalf("expected 1 token, got %d", len(resp.Data))
	}
	// Short tokens should not be masked (<=8 chars)
	if resp.Data[0].Token != "short" {
		t.Fatalf("expected unmasked short token, got %q", resp.Data[0].Token)
	}
}

func TestOAuthLoginURL_Format(t *testing.T) {
	cp := New([]OAuthConfig{
		{Provider: ProviderGitHub, ClientID: "my-client-id", RedirectURL: "http://localhost:3000/callback"},
	})

	url, err := cp.OAuthLoginURL(context.Background(), ProviderGitHub)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(url, "github.com") {
		t.Fatalf("expected github.com in URL, got %q", url)
	}
	if !strings.Contains(url, "client_id=my-client-id") {
		t.Fatalf("expected client_id in URL, got %q", url)
	}
	if !strings.Contains(url, "redirect_uri=http://localhost:3000/callback") {
		t.Fatalf("expected redirect_uri in URL, got %q", url)
	}
	if !strings.Contains(url, "state=") {
		t.Fatalf("expected state param in URL, got %q", url)
	}
}

func TestHTTPHandler_ProvisionEndpoint(t *testing.T) {
	cp := New(nil)
	handler := cp.HTTPHandler()

	t.Run("valid provision", func(t *testing.T) {
		body := `{"workspace_name":"test-ws","owner_email":"a@b.com","plan_id":"free"}`
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/provision", strings.NewReader(body)))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing workspace_name", func(t *testing.T) {
		body := `{"owner_email":"a@b.com"}`
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodPost, "/v1/provision", strings.NewReader(body)))
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestHTTPHandler_UsageEndpoint(t *testing.T) {
	cp := New(nil)
	cp.CreateSubscription("ws-test", "enterprise")
	handler := cp.HTTPHandler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/usage?workspace_id=ws-test", nil)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["allowed"] != true {
		t.Fatalf("expected allowed=true, got %v", resp["allowed"])
	}
}

func TestHTTPHandler_RevokeAgentToken(t *testing.T) {
	cp := New(nil)
	token, _ := cp.IssueAgentToken("ws-1", "test")
	handler := cp.HTTPHandler()

	t.Run("revoke existing", func(t *testing.T) {
		body := `{"token":"` + token.Token + `"}`
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodDelete, "/v1/agent-tokens", strings.NewReader(body)))
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("revoke nonexistent", func(t *testing.T) {
		body := `{"token":"nonexistent"}`
		rec := httptest.NewRecorder()
		req := withAdminKey(httptest.NewRequest(http.MethodDelete, "/v1/agent-tokens", strings.NewReader(body)))
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})
}
