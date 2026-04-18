package controlplane

import (
	"context"
	"testing"
)

func TestControlPlane_Plans(t *testing.T) {
	cp := New(nil)
	plans := cp.ListPlans()
	if len(plans) != 3 {
		t.Fatalf("expected 3 plans, got %d", len(plans))
	}
}

func TestControlPlane_Subscription(t *testing.T) {
	cp := New(nil)
	sub, err := cp.CreateSubscription("ws-1", "pro")
	if err != nil {
		t.Fatalf("create subscription failed: %v", err)
	}
	if sub.PlanID != "pro" {
		t.Errorf("expected pro plan, got %s", sub.PlanID)
	}
	if sub.Status != "active" {
		t.Errorf("expected active status, got %s", sub.Status)
	}

	_, err = cp.CreateSubscription("ws-1", "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent plan")
	}
}

func TestControlPlane_Usage(t *testing.T) {
	cp := New(nil)
	cp.CreateSubscription("ws-1", "free")

	ok, _ := cp.CheckUsage("ws-1")
	if !ok {
		t.Error("expected usage allowed")
	}

	// Record events up to limit
	for i := 0; i < 10001; i++ {
		cp.RecordEvent("ws-1")
	}
	ok, msg := cp.CheckUsage("ws-1")
	if ok {
		t.Errorf("expected usage blocked, got: %s", msg)
	}
}

func TestControlPlane_AgentToken(t *testing.T) {
	cp := New(nil)
	token, err := cp.IssueAgentToken("ws-1", "test-agent")
	if err != nil {
		t.Fatalf("issue token failed: %v", err)
	}

	validated, err := cp.ValidateAgentToken(token.Token)
	if err != nil {
		t.Fatalf("validate token failed: %v", err)
	}
	if validated.WorkspaceID != "ws-1" {
		t.Errorf("expected ws-1, got %s", validated.WorkspaceID)
	}

	_, err = cp.ValidateAgentToken("invalid")
	if err == nil {
		t.Error("expected error for invalid token")
	}
}

func TestControlPlane_OAuth(t *testing.T) {
	cp := New([]OAuthConfig{
		{Provider: ProviderGitHub, ClientID: "test-id", RedirectURL: "http://localhost/callback"},
	})

	url, err := cp.OAuthLoginURL(context.Background(), ProviderGitHub)
	if err != nil {
		t.Fatalf("oauth url failed: %v", err)
	}
	if url == "" {
		t.Error("expected non-empty URL")
	}

	_, err = cp.OAuthLoginURL(context.Background(), ProviderGoogle)
	if err == nil {
		t.Error("expected error for unconfigured provider")
	}
}

func TestControlPlane_User(t *testing.T) {
	cp := New(nil)
	err := cp.CreateUser(User{ID: "u-1", Email: "test@example.com", Name: "Test User", Provider: "github", WorkspaceID: "ws-1"})
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}

	u, err := cp.GetUser("u-1")
	if err != nil {
		t.Fatalf("get user failed: %v", err)
	}
	if u.Email != "test@example.com" {
		t.Errorf("expected test@example.com, got %s", u.Email)
	}

	_, err = cp.GetUser("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent user")
	}
}
