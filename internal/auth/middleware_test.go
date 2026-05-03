// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/workergraph/workergraph/internal/auth"
)

func TestOIDCMiddleware_NoAuthHeader(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mw := auth.OIDCMiddleware(mgr)

	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("handler should be called when no auth header")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestOIDCMiddleware_APIKeyPassthrough(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mw := auth.OIDCMiddleware(mgr)

	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer wg_test_key_value")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("handler should be called for API key tokens")
	}
}

func TestOIDCMiddleware_InvalidToken(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mw := auth.OIDCMiddleware(mgr)

	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler should not be called for invalid token")
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid.jwt.token")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestOIDCMiddleware_ValidToken(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mgr.RegisterTestKey("test-kid", &privKey.PublicKey)
	mw := auth.OIDCMiddleware(mgr)

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub":          "user-1",
		"email":        "test@example.com",
		"workspace_id": "ws-oidc",
		"role":         "admin",
		"exp":          jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat":          jwt.NewNumericDate(time.Now()),
	})
	tok.Header["kid"] = "test-kid"
	token, _ := tok.SignedString(privKey)

	called := false
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get("X-Workspace-ID") != "ws-oidc" {
			t.Errorf("expected X-Workspace-ID ws-oidc, got %s", r.Header.Get("X-Workspace-ID"))
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Fatal("handler should be called for valid token")
	}
}

func TestSSOHandler_HandleLogin_MissingProvider(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	handler := auth.NewSSOHandler(mgr)

	req := httptest.NewRequest(http.MethodGet, "/sso/login", nil)
	rec := httptest.NewRecorder()
	handler.HandleLogin(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSSOHandler_HandleLogin_UnknownProvider(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	handler := auth.NewSSOHandler(mgr)

	req := httptest.NewRequest(http.MethodGet, "/sso/login?provider=unknown", nil)
	rec := httptest.NewRecorder()
	handler.HandleLogin(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSSOHandler_HandleCallback_MissingParams(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	handler := auth.NewSSOHandler(mgr)

	req := httptest.NewRequest(http.MethodGet, "/sso/callback", nil)
	rec := httptest.NewRecorder()
	handler.HandleCallback(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestSSOHandler_HandleProviders_ReturnsJSON(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: "https://test.example.com", ClientID: "c1"},
		},
	})
	handler := auth.NewSSOHandler(mgr)

	req := httptest.NewRequest(http.MethodGet, "/sso/providers", nil)
	rec := httptest.NewRecorder()
	handler.HandleProviders(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	providers, ok := body["providers"].([]interface{})
	if !ok || len(providers) != 1 {
		t.Fatalf("expected 1 provider, got %v", body)
	}
}

func TestOIDCManager_ValidateToken_WithRoles(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	mgr.RegisterTestKey("role-kid", &privKey.PublicKey)

	tests := []struct {
		name     string
		role     string
		wantRole string
	}{
		{"admin role", "admin", "admin"},
		{"operator role", "operator", "operator"},
		{"viewer role", "viewer", "viewer"},
		{"empty role", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"sub":  "user-1",
				"role": tt.role,
				"exp":  jwt.NewNumericDate(time.Now().Add(time.Hour)),
				"iat":  jwt.NewNumericDate(time.Now()),
			})
			tok.Header["kid"] = "role-kid"
			token, _ := tok.SignedString(privKey)

			claims, err := mgr.ValidateToken(nil, token)
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			if claims.Role != tt.wantRole {
				t.Errorf("expected role %q, got %q", tt.wantRole, claims.Role)
			}
		})
	}
}

func TestOIDCManager_ValidateToken_MissingKid(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "user-1",
		"exp": jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat": jwt.NewNumericDate(time.Now()),
	})
	// Don't set kid
	token, _ := tok.SignedString(privKey)

	_, err := mgr.ValidateToken(nil, token)
	if err == nil {
		t.Fatal("expected error for missing kid")
	}
}

func TestOIDCManager_ValidateToken_UnknownKid(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "user-1",
		"exp": jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat": jwt.NewNumericDate(time.Now()),
	})
	tok.Header["kid"] = "unknown-kid"
	token, _ := tok.SignedString(privKey)

	_, err := mgr.ValidateToken(nil, token)
	if err == nil {
		t.Fatal("expected error for unknown kid")
	}
}

func TestTokenClaims_IsExpired_BoundaryValues(t *testing.T) {
	// Far future
	future := auth.TokenClaims{ExpiresAt: time.Now().Unix() + 86400}
	if future.IsExpired() {
		t.Error("far future token should not be expired")
	}

	// Zero expiration
	zero := auth.TokenClaims{ExpiresAt: 0}
	if !zero.IsExpired() {
		t.Error("zero expiration should be expired")
	}
}

func TestHasPrefix_PathBoundary(t *testing.T) {
	// These test the hasPrefix function indirectly through CheckPermission
	if auth.CheckPermission("viewer", "GET", "/v1/queues-extra") {
		t.Error("should not match /v1/queues-extra for /v1/queues prefix")
	}
	if !auth.CheckPermission("viewer", "GET", "/v1/queues/q1") {
		t.Error("should match /v1/queues/q1 for /v1/queues prefix")
	}
	if !auth.CheckPermission("viewer", "GET", "/v1/queues?filter=x") {
		t.Error("should match /v1/queues?filter=x for /v1/queues prefix")
	}
}
