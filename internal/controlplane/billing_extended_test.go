// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// --- OAuthConfig serialization security ---

func TestOAuthConfig_JSONExcludesClientSecret(t *testing.T) {
	t.Parallel()
	cfg := OAuthConfig{
		Provider:     ProviderGitHub,
		ClientID:     "client-123",
		ClientSecret: "secret-should-not-appear",
		RedirectURL:  "https://example.com/callback",
		Scopes:       []string{"read:user"},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(data), "secret-should-not-appear") {
		t.Fatal("ClientSecret must be excluded from JSON (json:\"-\" tag)")
	}
	if strings.Contains(string(data), "client_secret") {
		t.Fatal("client_secret field should not appear in JSON")
	}
}

func TestOAuthConfig_JSONRoundTrip(t *testing.T) {
	t.Parallel()
	cfg := OAuthConfig{
		Provider:     ProviderGoogle,
		ClientID:     "goog-123",
		ClientSecret: "server-secret",
		RedirectURL:  "https://app.com/auth",
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded OAuthConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.ClientSecret != "" {
		t.Fatal("ClientSecret should not be populated after JSON round-trip")
	}
	if decoded.ClientID != "goog-123" {
		t.Fatalf("expected ClientID goog-123, got %s", decoded.ClientID)
	}
}

// --- AgentToken tests ---

func TestAgentToken_IssueAndValidate(t *testing.T) {
	t.Parallel()
	cp := New(nil)

	token, err := cp.IssueAgentToken("ws-agent", "my-agent")
	if err != nil {
		t.Fatalf("IssueAgentToken: %v", err)
	}
	if token.Token == "" {
		t.Fatal("token must not be empty")
	}
	if !strings.HasPrefix(token.Token, "agt_") {
		t.Fatalf("token should start with agt_ prefix, got %s", token.Token)
	}

	validated, err := cp.ValidateAgentToken(token.Token)
	if err != nil {
		t.Fatalf("ValidateAgentToken: %v", err)
	}
	if validated.WorkspaceID != "ws-agent" {
		t.Fatalf("expected ws-agent, got %s", validated.WorkspaceID)
	}
	if validated.Name != "my-agent" {
		t.Fatalf("expected my-agent, got %s", validated.Name)
	}
}

func TestAgentToken_InvalidValidation(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	_, err := cp.ValidateAgentToken("agt_nonexistent")
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
	if !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("error should say invalid, got: %v", err)
	}
}

// --- Webhook duplicate/idempotency ---

func TestBillingWebhook_DuplicateEventIdempotency(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{}, cp)
	handler := bm.HandleWebhook()

	event := map[string]interface{}{
		"type": "checkout.session.completed",
		"data": map[string]string{"id": "evt_same_123"},
	}
	body, _ := json.Marshal(event)

	// Send exact same event twice → both should return 200
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %d: expected 200, got %d", i+1, rec.Code)
		}
	}
}

// --- Stripe API error handling ---

func TestBillingManager_StripeAPITimeout(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cp := New(nil)
	bm := NewBillingManager(StripeConfig{SecretKey: "sk_test", APIURL: srv.URL}, cp)
	bm.client.Timeout = 50 * time.Millisecond

	_, err := bm.CreateCheckoutSession(context.Background(), "ws-1", "pro", "https://s", "https://c")
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestBillingManager_StripeAPI5xxError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	cp := New(nil)
	bm := NewBillingManager(StripeConfig{SecretKey: "sk_test", APIURL: srv.URL}, cp)

	_, err := bm.CreateCheckoutSession(context.Background(), "ws-1", "pro", "https://s", "https://c")
	if err == nil {
		t.Fatal("expected error for 500")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Fatalf("error should mention status code: %v", err)
	}
}

// --- Plan downgrade mid-cycle ---

func TestPlanDowngrade_MidBillingCycle(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	sub, _ := cp.CreateSubscription("ws-down", "enterprise")
	if sub.PlanID != "enterprise" {
		t.Fatalf("expected enterprise, got %s", sub.PlanID)
	}

	// Record some usage
	for i := 0; i < 100; i++ {
		cp.RecordEvent("ws-down")
	}

	// Downgrade to free
	err := cp.UpgradeSubscription("ws-down", "free")
	if err != nil {
		t.Fatalf("downgrade failed: %v", err)
	}

	// Usage still counts - free plan has 10000 events
	ok, _ := cp.CheckUsage("ws-down")
	if !ok {
		t.Fatal("should still be within free tier limits after downgrade with 100 events")
	}
}

// --- Usage limit reached ---

func TestUsageLimit_FreePlanExhausted(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	cp.CreateSubscription("ws-exhaust", "free")

	// Free plan has 10000 events
	cp.mu.Lock()
	for id, sub := range cp.subscriptions {
		if sub.WorkspaceID == "ws-exhaust" {
			sub.EventsUsed = 10000
			cp.subscriptions[id] = sub
		}
	}
	cp.mu.Unlock()

	ok, msg := cp.CheckUsage("ws-exhaust")
	if ok {
		t.Fatalf("should have hit limit: %s", msg)
	}
	if !strings.Contains(msg, "limit reached") {
		t.Fatalf("expected limit reached message, got %q", msg)
	}
}

// --- Provision full workflow ---

func TestProvisionWorkspace_FullWorkflow(t *testing.T) {
	t.Parallel()
	cp := New(nil)

	result, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "acme-corp",
		OwnerEmail:    "admin@acme.com",
		PlanID:        "pro",
	})
	if err != nil {
		t.Fatalf("ProvisionWorkspace: %v", err)
	}

	// Verify subscription
	if result.Subscription.PlanID != "pro" {
		t.Fatalf("expected pro plan, got %s", result.Subscription.PlanID)
	}

	// Verify agent token works
	_, err = cp.ValidateAgentToken(result.AgentToken.Token)
	if err != nil {
		t.Fatalf("agent token validation failed: %v", err)
	}

	// Verify usage tracking works
	cp.RecordEvent(result.WorkspaceID)
	ok, _ := cp.CheckUsage(result.WorkspaceID)
	if !ok {
		t.Fatal("new workspace should be within limits")
	}
}
