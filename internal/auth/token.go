// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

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

// ValidateToken validates a JWT token with signature verification and returns the claims.
func (m *OIDCManager) ValidateToken(_ context.Context, token string) (*TokenClaims, error) {
	if token == "" {
		return nil, errors.New("oidc: empty token")
	}

	keyFunc := func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("oidc: unexpected signing method: %v", t.Header["alg"])
		}

		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("oidc: missing kid in token header")
		}

		key, err := m.getSigningKey(kid)
		if err != nil {
			return nil, err
		}
		return key, nil
	}

	parsed, err := jwt.Parse(token, keyFunc,
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	if err != nil {
		return nil, fmt.Errorf("oidc: token validation failed: %w", err)
	}

	mapClaims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok || !parsed.Valid {
		return nil, errors.New("oidc: invalid token claims")
	}

	claims := &TokenClaims{
		Subject: claimString(mapClaims, "sub"),
		Email:   claimString(mapClaims, "email"),
		Name:    claimString(mapClaims, "name"),
		Issuer:  claimString(mapClaims, "iss"),
		Audience: claimString(mapClaims, "aud"),
		WorkspaceID: claimString(mapClaims, "workspace_id"),
		Role:    claimString(mapClaims, "role"),
	}
	if exp, ok := mapClaims["exp"].(float64); ok {
		claims.ExpiresAt = int64(exp)
	}
	if iat, ok := mapClaims["iat"].(float64); ok {
		claims.IssuedAt = int64(iat)
	}

	return claims, nil
}

func claimString(claims jwt.MapClaims, key string) string {
	v, _ := claims[key].(string)
	return v
}

// parseJWTClaims extracts claims from a JWT without signature verification.
// Used only during ExchangeCode where the token was just received from the OIDC
// provider over a trusted TLS connection. For all other validation paths, use
// ValidateToken which performs full JWKS-based signature verification.
func parseJWTClaims(token string) (*TokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("oidc: invalid JWT format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("oidc: decode JWT payload: %w", err)
	}

	var claims TokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("oidc: parse JWT claims: %w", err)
	}

	return &claims, nil
}
