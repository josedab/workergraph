// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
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

// OIDCManager handles OIDC authentication flow.
type OIDCManager struct {
	mu        sync.RWMutex
	providers map[string]*OIDCProvider
	discovery map[string]*OIDCDiscovery
	client    *http.Client
	jwksKeys  map[string]*rsaPublicKeyEntry
}

// NewOIDCManager creates a new OIDC manager.
func NewOIDCManager(cfg OIDCConfig) *OIDCManager {
	mgr := &OIDCManager{
		providers: make(map[string]*OIDCProvider),
		discovery: make(map[string]*OIDCDiscovery),
		client:    &http.Client{Timeout: 10 * time.Second},
		jwksKeys:  make(map[string]*rsaPublicKeyEntry),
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
