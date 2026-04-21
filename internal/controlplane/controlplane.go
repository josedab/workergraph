package controlplane

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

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

// HTTPHandler returns HTTP handlers for the control plane API.
func (cp *ControlPlane) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/plans", cp.handleListPlans)
	mux.HandleFunc("POST /v1/subscriptions", cp.handleCreateSubscription)
	mux.HandleFunc("GET /v1/subscriptions", cp.handleListSubscriptions)
	mux.HandleFunc("POST /v1/agent-tokens", cp.handleIssueAgentToken)
	mux.HandleFunc("DELETE /v1/agent-tokens", cp.handleRevokeAgentToken)
	mux.HandleFunc("GET /v1/agent-tokens", cp.handleListAgentTokens)
	mux.HandleFunc("GET /v1/usage", cp.handleCheckUsage)
	mux.HandleFunc("GET /v1/usage/details", cp.handleUsageDetails)
	mux.HandleFunc("GET /v1/oauth/login", cp.handleOAuthLogin)
	mux.HandleFunc("POST /v1/users", cp.handleCreateUser)
	mux.HandleFunc("GET /v1/users", cp.handleGetUser)
	mux.HandleFunc("POST /v1/provision", cp.handleProvisionWorkspace)
	return mux
}

func (cp *ControlPlane) handleListPlans(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"data": cp.ListPlans()})
}

func (cp *ControlPlane) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		PlanID      string `json:"plan_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	sub, err := cp.CreateSubscription(req.WorkspaceID, req.PlanID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

func (cp *ControlPlane) handleIssueAgentToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorkspaceID string `json:"workspace_id"`
		Name        string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	token, err := cp.IssueAgentToken(req.WorkspaceID, req.Name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, token)
}

func (cp *ControlPlane) handleCheckUsage(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace_id required"})
		return
	}
	ok, msg := cp.CheckUsage(wsID)
	writeJSON(w, http.StatusOK, map[string]any{"allowed": ok, "message": msg})
}

func (cp *ControlPlane) handleOAuthLogin(w http.ResponseWriter, r *http.Request) {
	provider := OAuthProvider(r.URL.Query().Get("provider"))
	if provider == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider required"})
		return
	}
	url, err := cp.OAuthLoginURL(r.Context(), provider)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"login_url": url})
}

func (cp *ControlPlane) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		WorkspaceID string `json:"workspace_id"`
		Role        string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	if req.Email == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email required"})
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	user := User{
		Email:       req.Email,
		Name:        req.Name,
		Provider:    req.Provider,
		WorkspaceID: req.WorkspaceID,
		Role:        req.Role,
	}
	if err := cp.CreateUser(user); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (cp *ControlPlane) handleGetUser(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id required"})
		return
	}
	user, err := cp.GetUser(userID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": user})
}

func (cp *ControlPlane) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	cp.mu.RLock()
	var subs []Subscription
	for _, sub := range cp.subscriptions {
		if wsID == "" || sub.WorkspaceID == wsID {
			subs = append(subs, sub)
		}
	}
	cp.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"data": subs})
}

func (cp *ControlPlane) handleRevokeAgentToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	cp.mu.Lock()
	_, exists := cp.agentTokens[req.Token]
	if exists {
		delete(cp.agentTokens, req.Token)
	}
	cp.mu.Unlock()
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "token not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (cp *ControlPlane) handleListAgentTokens(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	cp.mu.RLock()
	var tokens []AgentToken
	for _, t := range cp.agentTokens {
		if wsID == "" || t.WorkspaceID == wsID {
			// Mask token for listing
			masked := t
			if len(masked.Token) > 8 {
				masked.Token = masked.Token[:8] + "..."
			}
			tokens = append(tokens, masked)
		}
	}
	cp.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"data": tokens})
}

func (cp *ControlPlane) handleUsageDetails(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspace_id required"})
		return
	}
	cp.mu.RLock()
	defer cp.mu.RUnlock()

	for _, sub := range cp.subscriptions {
		if sub.WorkspaceID == wsID && sub.Status == "active" {
			plan, ok := cp.plans[sub.PlanID]
			if !ok {
				continue
			}
			usagePct := 0.0
			if plan.EventsPerMonth > 0 {
				usagePct = float64(sub.EventsUsed) / float64(plan.EventsPerMonth) * 100
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"workspace_id":     wsID,
				"plan":             plan,
				"events_used":      sub.EventsUsed,
				"events_limit":     plan.EventsPerMonth,
				"usage_percentage": usagePct,
				"period_end":       sub.CurrentPeriodEnd,
				"status":           sub.Status,
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": wsID,
		"plan":         "free",
		"events_used":  0,
		"events_limit": 10000,
		"status":       "no_subscription",
	})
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

func (cp *ControlPlane) handleProvisionWorkspace(w http.ResponseWriter, r *http.Request) {
	var req ProvisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	result, err := cp.ProvisionWorkspace(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": result})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	buf, err := json.Marshal(data)
	if err != nil {
		slog.Error("controlplane: failed to encode response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	w.Write(buf)
}

func newID(prefix string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buf))
}
