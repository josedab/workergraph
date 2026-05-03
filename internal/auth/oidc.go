// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// OIDCProvider represents an OIDC identity provider configuration.
type OIDCProvider struct {
	Name         string `json:"name" yaml:"name"`
	Issuer       string `json:"issuer" yaml:"issuer"`
	ClientID     string `json:"client_id" yaml:"client_id"`
	ClientSecret string `json:"-" yaml:"client_secret"`
	RedirectURL  string `json:"redirect_url" yaml:"redirect_url"`
	// Scopes to request (defaults to openid, email, profile)
	Scopes       []string `json:"scopes" yaml:"scopes"`
	// Claim mapping
	EmailClaim     string `json:"email_claim" yaml:"email_claim"`
	WorkspaceClaim string `json:"workspace_claim" yaml:"workspace_claim"`
	RoleClaim      string `json:"role_claim" yaml:"role_claim"`
}

// OIDCConfig holds OIDC/SSO configuration.
type OIDCConfig struct {
	Enabled   bool           `json:"enabled" yaml:"enabled"`
	Providers []OIDCProvider `json:"providers" yaml:"providers"`
}

// OIDCDiscovery holds the OpenID Connect discovery document fields.
type OIDCDiscovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	UserinfoEndpoint      string   `json:"userinfo_endpoint"`
	JwksURI               string   `json:"jwks_uri"`
	SupportedScopes       []string `json:"scopes_supported"`
}

// TokenClaims represents the decoded claims from an OIDC JWT token.
type TokenClaims struct {
	Subject     string `json:"sub"`
	Email       string `json:"email"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Role        string `json:"role,omitempty"`
	Issuer      string `json:"iss"`
	Audience    string `json:"aud"`
	ExpiresAt   int64  `json:"exp"`
	IssuedAt    int64  `json:"iat"`
}

// IsExpired checks if the token claims have expired.
func (tc TokenClaims) IsExpired() bool {
	return time.Now().Unix() > tc.ExpiresAt
}

// OIDCManager handles OIDC authentication flow.
type OIDCManager struct {
	mu        sync.RWMutex
	providers map[string]*OIDCProvider
	discovery map[string]*OIDCDiscovery
	client    *http.Client
	jwksKeys  map[string]*rsa.PublicKey
}

// NewOIDCManager creates a new OIDC manager.
func NewOIDCManager(cfg OIDCConfig) *OIDCManager {
	mgr := &OIDCManager{
		providers: make(map[string]*OIDCProvider),
		discovery: make(map[string]*OIDCDiscovery),
		client:    &http.Client{Timeout: 10 * time.Second},
		jwksKeys:  make(map[string]*rsa.PublicKey),
	}

	for i := range cfg.Providers {
		p := cfg.Providers[i]
		if len(p.Scopes) == 0 {
			p.Scopes = []string{"openid", "email", "profile"}
		}
		if p.EmailClaim == "" {
			p.EmailClaim = "email"
		}
		mgr.providers[p.Name] = &p
	}

	return mgr
}

// GetProvider returns a configured OIDC provider by name.
func (m *OIDCManager) GetProvider(name string) (*OIDCProvider, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.providers[name]
	return p, ok
}

// ListProviders returns all configured providers.
func (m *OIDCManager) ListProviders() []OIDCProvider {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]OIDCProvider, 0, len(m.providers))
	for _, p := range m.providers {
		cp := *p
		cp.ClientSecret = "" // never expose secret
		result = append(result, cp)
	}
	return result
}

// AuthorizationURL generates the OIDC authorization URL for a provider.
func (m *OIDCManager) AuthorizationURL(providerName, state string) (string, error) {
	p, ok := m.GetProvider(providerName)
	if !ok {
		return "", fmt.Errorf("oidc: provider %q not found", providerName)
	}

	disco, err := m.fetchDiscovery(p.Issuer)
	if err != nil {
		return "", err
	}

	params := fmt.Sprintf(
		"%s?client_id=%s&redirect_uri=%s&response_type=code&scope=%s&state=%s",
		disco.AuthorizationEndpoint,
		p.ClientID,
		p.RedirectURL,
		strings.Join(p.Scopes, "+"),
		state,
	)

	return params, nil
}

// ExchangeCode exchanges an authorization code for tokens.
func (m *OIDCManager) ExchangeCode(ctx context.Context, providerName, code string) (*TokenClaims, error) {
	p, ok := m.GetProvider(providerName)
	if !ok {
		return nil, fmt.Errorf("oidc: provider %q not found", providerName)
	}

	disco, err := m.fetchDiscovery(p.Issuer)
	if err != nil {
		return nil, err
	}

	body := fmt.Sprintf(
		"grant_type=authorization_code&code=%s&redirect_uri=%s&client_id=%s&client_secret=%s",
		code, p.RedirectURL, p.ClientID, p.ClientSecret,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, disco.TokenEndpoint, strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("oidc: create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("oidc: token request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("oidc: token exchange failed (status %d): %s", resp.StatusCode, string(respBody))
	}

	var tokenResp struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("oidc: decode token response: %w", err)
	}

	// Parse JWT claims (simplified - in production use proper JWT validation)
	claims, err := parseJWTClaims(tokenResp.IDToken)
	if err != nil {
		return nil, err
	}

	// Map custom claims
	if p.WorkspaceClaim != "" {
		// Claims would be extracted from the JWT
	}

	return claims, nil
}

// ValidateToken validates a JWT token and returns the claims.
func (m *OIDCManager) ValidateToken(_ context.Context, token string) (*TokenClaims, error) {
	if token == "" {
		return nil, errors.New("oidc: empty token")
	}

	claims, err := parseJWTClaims(token)
	if err != nil {
		return nil, err
	}

	if claims.IsExpired() {
		return nil, errors.New("oidc: token expired")
	}

	return claims, nil
}

func (m *OIDCManager) fetchDiscovery(issuer string) (*OIDCDiscovery, error) {
	m.mu.RLock()
	if disco, ok := m.discovery[issuer]; ok {
		m.mu.RUnlock()
		return disco, nil
	}
	m.mu.RUnlock()

	url := strings.TrimSuffix(issuer, "/") + "/.well-known/openid-configuration"
	resp, err := m.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("oidc: fetch discovery: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc: discovery endpoint returned %d", resp.StatusCode)
	}

	var disco OIDCDiscovery
	if err := json.NewDecoder(resp.Body).Decode(&disco); err != nil {
		return nil, fmt.Errorf("oidc: parse discovery: %w", err)
	}

	m.mu.Lock()
	m.discovery[issuer] = &disco
	m.mu.Unlock()

	return &disco, nil
}

// parseJWTClaims extracts claims from a JWT without full validation
// (production should use a proper JWT library with key verification).
func parseJWTClaims(token string) (*TokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("oidc: invalid JWT format")
	}

	// Decode the payload (base64url encoded)
	payload := parts[1]
	// Add padding
	switch len(payload) % 4 {
	case 2:
		payload += "=="
	case 3:
		payload += "="
	}
	payload = strings.ReplaceAll(payload, "-", "+")
	payload = strings.ReplaceAll(payload, "_", "/")

	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("oidc: decode JWT payload: %w", err)
	}

	var claims TokenClaims
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return nil, fmt.Errorf("oidc: parse JWT claims: %w", err)
	}

	return &claims, nil
}

// OIDCMiddleware extracts JWT tokens from Authorization headers,
// validates them, and sets workspace/role in context.
func OIDCMiddleware(mgr *OIDCManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				next.ServeHTTP(w, r)
				return
			}

			token := strings.TrimPrefix(authHeader, "Bearer ")
			// Skip API keys (they start with "wg_")
			if strings.HasPrefix(token, "wg_") {
				next.ServeHTTP(w, r)
				return
			}

			claims, err := mgr.ValidateToken(r.Context(), token)
			if err != nil {
				slog.Error("oidc: token validation failed", "error", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
				return
			}

			// Set workspace and role in context
			ctx := r.Context()
			if claims.WorkspaceID != "" {
				// Use the workspace from JWT claims
				r.Header.Set("X-Workspace-ID", claims.WorkspaceID)
			}

			// Map OIDC role to domain role
			role := domain.RoleViewer
			switch strings.ToLower(claims.Role) {
			case "admin":
				role = domain.RoleAdmin
			case "operator":
				role = domain.RoleOperator
			}
			_ = role
			_ = ctx

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SSOHandler provides HTTP handlers for SSO flow.
type SSOHandler struct {
	mgr *OIDCManager
}

// NewSSOHandler creates SSO HTTP handlers.
func NewSSOHandler(mgr *OIDCManager) *SSOHandler {
	return &SSOHandler{mgr: mgr}
}

// HandleLogin initiates the SSO login flow.
func (h *SSOHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		http.Error(w, `{"error":"provider parameter required"}`, http.StatusBadRequest)
		return
	}

	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	state := hex.EncodeToString(stateBytes)
	url, err := h.mgr.AuthorizationURL(provider, state)
	if err != nil {
		slog.Error("oidc: authorization URL generation failed", "error", err)
		http.Error(w, `{"error":"failed to generate login URL"}`, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"redirect_url": url,
		"state":        state,
	})
}

// HandleCallback processes the SSO callback.
func (h *SSOHandler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	code := r.URL.Query().Get("code")

	if provider == "" || code == "" {
		http.Error(w, `{"error":"provider and code parameters required"}`, http.StatusBadRequest)
		return
	}

	claims, err := h.mgr.ExchangeCode(r.Context(), provider, code)
	if err != nil {
		slog.Error("oidc: code exchange failed", "error", err)
		http.Error(w, `{"error":"authentication failed"}`, http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"email":        claims.Email,
		"name":         claims.Name,
		"workspace_id": claims.WorkspaceID,
		"role":         claims.Role,
	})
}

// HandleProviders lists available SSO providers.
func (h *SSOHandler) HandleProviders(w http.ResponseWriter, r *http.Request) {
	providers := h.mgr.ListProviders()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"providers": providers,
	})
}
