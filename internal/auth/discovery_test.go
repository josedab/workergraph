// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/workergraph/workergraph/internal/auth"
)

func TestOIDCManager_AuthorizationURL_WithDiscovery(t *testing.T) {
	disco := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"issuer":                 "https://test.example.com",
			"authorization_endpoint": "https://test.example.com/authorize",
			"token_endpoint":         "https://test.example.com/token",
			"jwks_uri":               "https://test.example.com/.well-known/jwks.json",
		})
	}))
	defer disco.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: disco.URL, ClientID: "client-123", RedirectURL: "http://localhost/callback"},
		},
	})

	url, err := mgr.AuthorizationURL("test", "state-123")
	if err != nil {
		t.Fatalf("auth url: %v", err)
	}
	if url == "" {
		t.Fatal("expected non-empty url")
	}
}

func TestOIDCManager_AuthorizationURL_ProviderNotFound(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	_, err := mgr.AuthorizationURL("nonexistent", "state")
	if err == nil {
		t.Fatal("expected error for missing provider")
	}
}

func TestOIDCManager_ExchangeCode_ProviderNotFound(t *testing.T) {
	mgr := auth.NewOIDCManager(auth.OIDCConfig{})
	_, err := mgr.ExchangeCode(context.Background(), "nonexistent", "code")
	if err == nil {
		t.Fatal("expected error for missing provider")
	}
}

func TestOIDCManager_ExchangeCode_Success(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	// Create a signed ID token
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub":   "user-1",
		"email": "user@example.com",
		"exp":   jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat":   jwt.NewNumericDate(time.Now()),
	})
	tok.Header["kid"] = "test-kid"
	idToken, _ := tok.SignedString(privKey)

	// Mock token endpoint
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"issuer":                 "https://test.example.com",
				"authorization_endpoint": "https://test.example.com/authorize",
				"token_endpoint":         "http://" + r.Host + "/token",
			})
			return
		}
		if r.URL.Path == "/token" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id_token":     idToken,
				"access_token": "access-123",
			})
			return
		}
		// Discovery endpoint
		json.NewEncoder(w).Encode(map[string]interface{}{
			"issuer":         "https://test.example.com",
			"token_endpoint": "http://" + r.Host + "/token",
		})
	}))
	defer tokenSrv.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: tokenSrv.URL, ClientID: "c1", ClientSecret: "s1"},
		},
	})

	claims, err := mgr.ExchangeCode(context.Background(), "test", "auth-code-123")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if claims.Email != "user@example.com" {
		t.Errorf("expected user@example.com, got %s", claims.Email)
	}
}

func TestOIDCManager_ExchangeCode_TokenEndpointError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"issuer":         "https://test.example.com",
				"token_endpoint": "http://" + r.Host + "/token",
			})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer srv.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: srv.URL, ClientID: "c1", ClientSecret: "s1"},
		},
	})

	_, err := mgr.ExchangeCode(context.Background(), "test", "bad-code")
	if err == nil {
		t.Fatal("expected error for failed token exchange")
	}
}

func TestOIDCManager_FetchDiscovery_Caching(t *testing.T) {
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		json.NewEncoder(w).Encode(map[string]interface{}{
			"issuer":                 "https://test.example.com",
			"authorization_endpoint": "https://test.example.com/authorize",
			"token_endpoint":         "https://test.example.com/token",
		})
	}))
	defer srv.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: srv.URL, ClientID: "c1"},
		},
	})

	// Call AuthorizationURL twice - discovery should be cached
	mgr.AuthorizationURL("test", "s1")
	mgr.AuthorizationURL("test", "s2")

	if callCount != 1 {
		t.Errorf("expected 1 discovery call (cached), got %d", callCount)
	}
}

func TestOIDCManager_JWKS_Integration(t *testing.T) {
	privKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	kid := "jwks-test-kid"

	// Encode public key as JWK
	nBytes := privKey.PublicKey.N.Bytes()
	eBytes := big.NewInt(int64(privKey.PublicKey.E)).Bytes()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"issuer":   "https://test.example.com",
				"jwks_uri": "http://" + r.Host + "/jwks",
			})
			return
		}
		if r.URL.Path == "/jwks" {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"keys": []map[string]interface{}{
					{
						"kid": kid,
						"kty": "RSA",
						"use": "sig",
						"alg": "RS256",
						"n":   base64.RawURLEncoding.EncodeToString(nBytes),
						"e":   base64.RawURLEncoding.EncodeToString(eBytes),
					},
				},
			})
			return
		}
	}))
	defer srv.Close()

	mgr := auth.NewOIDCManager(auth.OIDCConfig{
		Providers: []auth.OIDCProvider{
			{Name: "test", Issuer: srv.URL, ClientID: "c1"},
		},
	})

	// Create a signed JWT with the kid
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "user-1",
		"exp": jwt.NewNumericDate(time.Now().Add(time.Hour)),
		"iat": jwt.NewNumericDate(time.Now()),
	})
	tok.Header["kid"] = kid
	token, _ := tok.SignedString(privKey)

	claims, err := mgr.ValidateToken(nil, token)
	if err != nil {
		t.Fatalf("validate with JWKS: %v", err)
	}
	if claims.Subject != "user-1" {
		t.Errorf("expected sub user-1, got %s", claims.Subject)
	}
}
