// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ControlPlane manages the SaaS control plane including auth, billing, and agent connections.
type ControlPlane struct {
	mu            sync.RWMutex
	users         map[string]User
	subscriptions map[string]Subscription
	agentTokens   map[string]AgentToken
	plans         map[string]Plan
	oauthConfigs  []OAuthConfig
}

// New creates a new control plane.
func New(oauthConfigs []OAuthConfig) *ControlPlane {
	cp := &ControlPlane{
		users:         make(map[string]User),
		subscriptions: make(map[string]Subscription),
		agentTokens:   make(map[string]AgentToken),
		plans:         defaultPlans(),
		oauthConfigs:  oauthConfigs,
	}
	return cp
}

func defaultPlans() map[string]Plan {
	return map[string]Plan{
		"free": {ID: "free", Name: "Free", EventsPerMonth: 10000, PriceMonthly: 0, Features: []string{"3 queues", "1 adapter", "community support"}},
		"pro":  {ID: "pro", Name: "Pro", EventsPerMonth: 500000, PriceMonthly: 49, Features: []string{"unlimited queues", "all adapters", "priority support", "forecasting"}},
		"enterprise": {ID: "enterprise", Name: "Enterprise", EventsPerMonth: -1, PriceMonthly: 299, Features: []string{"unlimited everything", "SSO", "dedicated support", "SLA"}},
	}
}

// CreateUser registers a new user from OAuth callback.
func (cp *ControlPlane) CreateUser(user User) error {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if user.ID == "" {
		user.ID = newID("user")
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now().UTC()
	}
	cp.users[user.ID] = user
	return nil
}

// GetUser retrieves a user by ID.
func (cp *ControlPlane) GetUser(id string) (User, error) {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	u, ok := cp.users[id]
	if !ok {
		return User{}, errors.New("user not found")
	}
	return u, nil
}

// CreateSubscription creates a billing subscription for a workspace.
func (cp *ControlPlane) CreateSubscription(workspaceID, planID string) (*Subscription, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	plan, ok := cp.plans[planID]
	if !ok {
		return nil, fmt.Errorf("plan %q not found", planID)
	}
	sub := Subscription{
		ID:               newID("sub"),
		WorkspaceID:      workspaceID,
		PlanID:           plan.ID,
		Status:           "active",
		EventsUsed:       0,
		CurrentPeriodEnd: time.Now().UTC().Add(30 * 24 * time.Hour),
	}
	cp.subscriptions[sub.ID] = sub
	return &sub, nil
}

// CheckUsage checks if a workspace is within its plan limits.
func (cp *ControlPlane) CheckUsage(workspaceID string) (bool, string) {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	for _, sub := range cp.subscriptions {
		if sub.WorkspaceID == workspaceID && sub.Status == "active" {
			plan, ok := cp.plans[sub.PlanID]
			if !ok {
				continue
			}
			if plan.EventsPerMonth < 0 {
				return true, "unlimited"
			}
			if sub.EventsUsed >= plan.EventsPerMonth {
				return false, fmt.Sprintf("limit reached: %d/%d events", sub.EventsUsed, plan.EventsPerMonth)
			}
			return true, fmt.Sprintf("%d/%d events used", sub.EventsUsed, plan.EventsPerMonth)
		}
	}
	return true, "no subscription (free tier)"
}

// RecordEvent increments the event counter for a workspace.
func (cp *ControlPlane) RecordEvent(workspaceID string) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	for id, sub := range cp.subscriptions {
		if sub.WorkspaceID == workspaceID && sub.Status == "active" {
			sub.EventsUsed++
			cp.subscriptions[id] = sub
			return
		}
	}
}

// IssueAgentToken creates a new agent connection token for a workspace.
func (cp *ControlPlane) IssueAgentToken(workspaceID, name string) (*AgentToken, error) {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	token := AgentToken{
		Token:       newID("agt"),
		WorkspaceID: workspaceID,
		Name:        name,
		CreatedAt:   time.Now().UTC(),
	}
	cp.agentTokens[token.Token] = token
	return &token, nil
}

// ValidateAgentToken checks if an agent token is valid.
func (cp *ControlPlane) ValidateAgentToken(token string) (*AgentToken, error) {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	t, ok := cp.agentTokens[token]
	if !ok {
		return nil, errors.New("invalid agent token")
	}
	return &t, nil
}

// ListPlans returns all available billing plans.
func (cp *ControlPlane) ListPlans() []Plan {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	plans := make([]Plan, 0, len(cp.plans))
	for _, p := range cp.plans {
		plans = append(plans, p)
	}
	return plans
}

// OAuthLoginURL generates the OAuth authorization URL for a provider.
func (cp *ControlPlane) OAuthLoginURL(_ context.Context, provider OAuthProvider) (string, error) {
	for _, cfg := range cp.oauthConfigs {
		if cfg.Provider == provider {
			state := newID("state")
			return fmt.Sprintf("https://%s.com/oauth/authorize?client_id=%s&redirect_uri=%s&state=%s",
				provider, cfg.ClientID, cfg.RedirectURL, state), nil
		}
	}
	return "", fmt.Errorf("provider %q not configured", provider)
}

// ProvisionWorkspace creates a new workspace with subscription and agent token.
func (cp *ControlPlane) ProvisionWorkspace(req ProvisionRequest) (*ProvisionResult, error) {
	if req.WorkspaceName == "" {
		return nil, errors.New("workspace_name required")
	}
	if req.OwnerEmail == "" {
		return nil, errors.New("owner_email required")
	}
	if req.PlanID == "" {
		req.PlanID = "free"
	}

	wsID := newID("ws")

	// Create subscription
	sub, err := cp.CreateSubscription(wsID, req.PlanID)
	if err != nil {
		return nil, fmt.Errorf("provision: create subscription: %w", err)
	}

	// Issue agent token
	token, err := cp.IssueAgentToken(wsID, req.WorkspaceName+"-agent")
	if err != nil {
		return nil, fmt.Errorf("provision: issue token: %w", err)
	}

	// Create owner user
	cp.CreateUser(User{
		Email:       req.OwnerEmail,
		Name:        req.OwnerEmail,
		WorkspaceID: wsID,
		Role:        "admin",
	})

	return &ProvisionResult{
		WorkspaceID:  wsID,
		Subscription: sub,
		AgentToken:   token,
		Status:       "provisioned",
	}, nil
}

func newID(prefix string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buf))
}
