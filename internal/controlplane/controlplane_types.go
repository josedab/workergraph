// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import "time"

// OAuthProvider represents a supported OAuth2/OIDC provider.
type OAuthProvider string

const (
	ProviderGoogle OAuthProvider = "google"
	ProviderGitHub OAuthProvider = "github"
)

// OAuthConfig configures an OAuth2/OIDC provider.
type OAuthConfig struct {
	Provider     OAuthProvider `json:"provider" yaml:"provider"`
	ClientID     string        `json:"client_id" yaml:"client_id"`
	ClientSecret string        `json:"-" yaml:"client_secret"`
	RedirectURL  string        `json:"redirect_url" yaml:"redirect_url"`
	Scopes       []string      `json:"scopes" yaml:"scopes"`
}

// User represents an authenticated user in the control plane.
type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Provider    string    `json:"provider"`
	WorkspaceID string    `json:"workspace_id"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

// Plan represents a billing plan.
type Plan struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	EventsPerMonth int64  `json:"events_per_month"`
	PriceMonthly  float64 `json:"price_monthly"`
	Features      []string `json:"features"`
}

// Subscription tracks a workspace's billing subscription.
type Subscription struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspace_id"`
	PlanID          string    `json:"plan_id"`
	Status          string    `json:"status"`
	EventsUsed      int64     `json:"events_used"`
	CurrentPeriodEnd time.Time `json:"current_period_end"`
	StripeCustomerID string   `json:"stripe_customer_id,omitempty"`
}

// AgentToken is a token used by workergraph-agent to connect to the control plane.
type AgentToken struct {
	Token       string    `json:"token"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"created_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// ProvisionRequest represents a workspace provisioning request.
type ProvisionRequest struct {
	WorkspaceName string `json:"workspace_name"`
	OwnerEmail    string `json:"owner_email"`
	PlanID        string `json:"plan_id"`
}

// ProvisionResult represents the result of workspace provisioning.
type ProvisionResult struct {
	WorkspaceID  string     `json:"workspace_id"`
	Subscription *Subscription `json:"subscription"`
	AgentToken   *AgentToken   `json:"agent_token"`
	Status       string     `json:"status"`
}
