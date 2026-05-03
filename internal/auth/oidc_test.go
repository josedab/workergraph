// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/workergraph/workergraph/internal/auth"
)

func TestOIDCManager_ListProviders(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Enabled: true,
		Providers: []auth.OIDCProvider{
			{Name: "google", Issuer: "https://accounts.google.com", ClientID: "client-123", ClientSecret: "secret"},
			{Name: "okta", Issuer: "https://myorg.okta.com", ClientID: "client-456", ClientSecret: "secret2"},
		},
	})

	providers := mgr.ListProviders()
	if len(providers) != 2 {
		t.Fatalf("expected 2 providers, got %d", len(providers))
	}

	// Client secrets should be redacted
	for _, p := range providers {
		if p.ClientSecret != "" {
			t.Errorf("client secret should be empty in listing, got %s", p.ClientSecret)
		}
	}
}

func TestOIDCManager_GetProvider(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "google", Issuer: "https://accounts.google.com", ClientID: "client-123"},
		},
	})

	p, ok := mgr.GetProvider("google")
	if !ok {
		t.Fatal("expected to find google provider")
	}
	if p.ClientID != "client-123" {
		t.Errorf("expected client-123, got %s", p.ClientID)
	}

	_, ok = mgr.GetProvider("nonexistent")
	if ok {
		t.Error("expected not to find nonexistent provider")
	}
}

func TestOIDCManager_DefaultScopes(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: "https://test.example.com", ClientID: "c1"},
		},
	})

	p, _ := mgr.GetProvider("test")
	if len(p.Scopes) != 3 {
		t.Errorf("expected 3 default scopes, got %d", len(p.Scopes))
	}
}

func TestTokenClaims_IsExpired(t *testing.T) {
	expired := auth.TokenClaims{ExpiresAt: time.Now().Unix() - 100}
	if !expired.IsExpired() {
		t.Error("expected expired")
	}

	valid := auth.TokenClaims{ExpiresAt: time.Now().Unix() + 3600}
	if valid.IsExpired() {
		t.Error("expected not expired")
	}
}

func TestOIDCManager_ValidateToken(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	const testKid = "test-key-1"
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mgr.RegisterTestKey(testKid, &privKey.PublicKey)

	// Create a properly signed JWT
	token := makeTestJWT(t, privKey, testKid, jwt.MapClaims{
		"sub":   "user-123",
		"email": "user@example.com",
		"name":  "Test User",
		"exp":   jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat":   jwt.NewNumericDate(time.Now()),
		"iss":   "https://test.example.com",
	})

	result, err := mgr.ValidateToken(nil, token)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if result.Email != "user@example.com" {
		t.Errorf("expected email user@example.com, got %s", result.Email)
	}

	// Expired token
	expiredToken := makeTestJWT(t, privKey, testKid, jwt.MapClaims{
		"sub": "user-123",
		"exp": jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		"iat": jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
	})
	_, err = mgr.ValidateToken(nil, expiredToken)
	if err == nil {
		t.Error("expected error for expired token")
	}

	// Empty token
	_, err = mgr.ValidateToken(nil, "")
	if err == nil {
		t.Error("expected error for empty token")
	}

	// Invalid JWT format
	_, err = mgr.ValidateToken(nil, "not-a-jwt")
	if err == nil {
		t.Error("expected error for invalid JWT")
	}
}

func TestSSOHandler_HandleProviders(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "google", Issuer: "https://accounts.google.com", ClientID: "c1"},
		},
	})

	handler := auth.NewSSOHandler(mgr)
	if handler == nil {
		t.Fatal("expected non-nil handler")
	}
}

func makeTestJWT(t *testing.T, key *rsa.PrivateKey, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign JWT: %v", err)
	}
	return signed
}
