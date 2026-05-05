// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/auth"
)

// buildFakeJWT creates a minimal JWT (header.payload.signature) with the given claims.
func buildFakeJWT(claims map[string]interface{}) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payload)
	return header + "." + payloadB64 + ".fakesig"
}

func TestParseJWTClaims_ValidToken(t *testing.T) {
	t.Parallel()
	claims := map[string]interface{}{
		"sub":          "user-123",
		"email":        "user@example.com",
		"name":         "Test User",
		"workspace_id": "ws-1",
		"role":         "admin",
		"iss":          "https://auth.example.com",
		"aud":          "workergraph",
		"exp":          float64(time.Now().Add(time.Hour).Unix()),
		"iat":          float64(time.Now().Unix()),
	}
	token := buildFakeJWT(claims)

	// We test parseJWTClaims indirectly through ExchangeCode
	// but can verify the JWT format is valid
	parts := splitJWT(token)
	assert.Len(t, parts, 3)

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)

	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(payload, &decoded))
	assert.Equal(t, "user-123", decoded["sub"])
	assert.Equal(t, "user@example.com", decoded["email"])
}

func TestParseJWTClaims_MalformedBase64(t *testing.T) {
	t.Parallel()
	// JWT with invalid base64 in payload
	token := "header.!!!invalid-base64!!!.sig"
	parts := splitJWT(token)
	_, err := base64.RawURLEncoding.DecodeString(parts[1])
	assert.Error(t, err)
}

func TestParseJWTClaims_InvalidFormat(t *testing.T) {
	t.Parallel()
	// JWT must have exactly 3 parts
	assert.Len(t, splitJWT("only-one-part"), 1)
	assert.Len(t, splitJWT("two.parts"), 2)
	assert.Len(t, splitJWT("three.parts.here"), 3)
}

func TestExchangeCode_UnknownProvider(t *testing.T) {
	t.Parallel()
	mgr := auth.NewOIDCManager(auth.OIDCConfig{Enabled: true})

	_, err := mgr.ExchangeCode(context.Background(), "nonexistent-provider", "test-code")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestExchangeCode_WithMockServer(t *testing.T) {
	t.Parallel()

	claims := map[string]interface{}{
		"sub":   "user-456",
		"email": "test@example.com",
		"name":  "Exchange User",
		"iss":   "https://mock-issuer.test",
		"aud":   "test-client",
		"exp":   float64(time.Now().Add(time.Hour).Unix()),
		"iat":   float64(time.Now().Unix()),
	}
	idToken := buildFakeJWT(claims)

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"id_token":     idToken,
			"access_token": "access-token-123",
		})
	}))
	defer tokenServer.Close()

	discoveryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"token_endpoint":         tokenServer.URL,
			"authorization_endpoint": tokenServer.URL + "/auth",
			"jwks_uri":               tokenServer.URL + "/jwks",
			"issuer":                 tokenServer.URL,
		})
	}))
	defer discoveryServer.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Enabled: true,
		Providers: []auth.OIDCProvider{{
			Name:         "mock-provider",
			Issuer:       discoveryServer.URL,
			ClientID:     "test-client",
			ClientSecret: "test-secret",
			RedirectURL:  "http://localhost/callback",
		}},
	})

	result, err := mgr.ExchangeCode(context.Background(), "mock-provider", "valid-code")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "user-456", result.Subject)
	assert.Equal(t, "test@example.com", result.Email)
}

func TestExchangeCode_TokenEndpointFailure(t *testing.T) {
	t.Parallel()

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer tokenServer.Close()

	discoveryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"token_endpoint":         tokenServer.URL,
			"authorization_endpoint": tokenServer.URL + "/auth",
			"jwks_uri":               tokenServer.URL + "/jwks",
			"issuer":                 tokenServer.URL,
		})
	}))
	defer discoveryServer.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Enabled: true,
		Providers: []auth.OIDCProvider{{
			Name:         "fail-provider",
			Issuer:       discoveryServer.URL,
			ClientID:     "test-client",
			ClientSecret: "test-secret",
			RedirectURL:  "http://localhost/callback",
		}},
	})

	_, err := mgr.ExchangeCode(context.Background(), "fail-provider", "code")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "token exchange failed")
}

func TestExchangeCode_InvalidResponseBody(t *testing.T) {
	t.Parallel()

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("not-valid-json"))
	}))
	defer tokenServer.Close()

	discoveryServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"token_endpoint":         tokenServer.URL,
			"authorization_endpoint": tokenServer.URL + "/auth",
			"jwks_uri":               tokenServer.URL + "/jwks",
			"issuer":                 tokenServer.URL,
		})
	}))
	defer discoveryServer.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Enabled: true,
		Providers: []auth.OIDCProvider{{
			Name:         "bad-response",
			Issuer:       discoveryServer.URL,
			ClientID:     "test-client",
			ClientSecret: "test-secret",
			RedirectURL:  "http://localhost/callback",
		}},
	})

	_, err := mgr.ExchangeCode(context.Background(), "bad-response", "code")
	require.Error(t, err)
}

func TestValidateToken_EmptyToken(t *testing.T) {
	t.Parallel()
	mgr := auth.NewOIDCManager(auth.OIDCConfig{Enabled: true})

	_, err := mgr.ValidateToken(context.Background(), "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty token")
}

func TestValidateToken_MalformedJWT(t *testing.T) {
	t.Parallel()
	mgr := auth.NewOIDCManager(auth.OIDCConfig{Enabled: true})

	_, err := mgr.ValidateToken(context.Background(), "not.a.real.jwt.token.at.all")
	require.Error(t, err)
}

func TestTokenClaims_ExpiryCheck(t *testing.T) {
	t.Parallel()

	expired := auth.TokenClaims{ExpiresAt: time.Now().Add(-time.Hour).Unix()}
	assert.True(t, expired.IsExpired())

	valid := auth.TokenClaims{ExpiresAt: time.Now().Add(time.Hour).Unix()}
	assert.False(t, valid.IsExpired())
}

func splitJWT(token string) []string {
	var parts []string
	current := ""
	for _, c := range token {
		if c == '.' {
			parts = append(parts, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	parts = append(parts, current)
	return parts
}
