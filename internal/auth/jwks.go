// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
)

// rsaPublicKeyEntry wraps an RSA public key for storage in the JWKS cache.
type rsaPublicKeyEntry = rsa.PublicKey

// RegisterTestKey registers an RSA public key for a given kid. Intended for testing.
func (m *OIDCManager) RegisterTestKey(kid string, pub *rsa.PublicKey) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jwksKeys[kid] = pub
}

// jwksResponse represents the JSON Web Key Set response.
type jwksResponse struct {
	Keys []jwksKey `json:"keys"`
}

type jwksKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// getSigningKey retrieves the RSA public key for a given key ID from cached JWKS keys,
// refreshing from provider JWKS endpoints if necessary.
func (m *OIDCManager) getSigningKey(kid string) (*rsa.PublicKey, error) {
	m.mu.RLock()
	if key, ok := m.jwksKeys[kid]; ok {
		m.mu.RUnlock()
		return key, nil
	}
	m.mu.RUnlock()

	// Refresh JWKS keys from all providers
	if err := m.refreshJWKS(); err != nil {
		return nil, fmt.Errorf("oidc: refresh JWKS: %w", err)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	key, ok := m.jwksKeys[kid]
	if !ok {
		return nil, fmt.Errorf("oidc: no key found for kid %q", kid)
	}
	return key, nil
}

// refreshJWKS fetches JWKS from all configured providers and caches public keys.
func (m *OIDCManager) refreshJWKS() error {
	m.mu.RLock()
	providers := make([]*OIDCProvider, 0, len(m.providers))
	for _, p := range m.providers {
		providers = append(providers, p)
	}
	m.mu.RUnlock()

	for _, p := range providers {
		disco, err := m.fetchDiscovery(p.Issuer)
		if err != nil {
			slog.Warn("oidc: failed to fetch discovery for JWKS refresh", "issuer", p.Issuer, "error", err)
			continue
		}
		if disco.JwksURI == "" {
			continue
		}

		resp, err := m.client.Get(disco.JwksURI)
		if err != nil {
			slog.Warn("oidc: failed to fetch JWKS", "uri", disco.JwksURI, "error", err)
			continue
		}

		var jwks jwksResponse
		err = json.NewDecoder(resp.Body).Decode(&jwks)
		resp.Body.Close()
		if err != nil {
			slog.Warn("oidc: failed to parse JWKS", "uri", disco.JwksURI, "error", err)
			continue
		}

		m.mu.Lock()
		for _, k := range jwks.Keys {
			if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") {
				continue
			}
			pubKey, err := parseRSAPublicKey(k.N, k.E)
			if err != nil {
				slog.Warn("oidc: failed to parse JWKS key", "kid", k.Kid, "error", err)
				continue
			}
			m.jwksKeys[k.Kid] = pubKey
		}
		m.mu.Unlock()
	}
	return nil
}

// parseRSAPublicKey constructs an RSA public key from base64url-encoded modulus and exponent.
func parseRSAPublicKey(nStr, eStr string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nStr)
	if err != nil {
		return nil, fmt.Errorf("decode modulus: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eStr)
	if err != nil {
		return nil, fmt.Errorf("decode exponent: %w", err)
	}

	n := new(big.Int).SetBytes(nBytes)
	e := new(big.Int).SetBytes(eBytes)
	if !e.IsInt64() {
		return nil, errors.New("exponent too large")
	}

	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}
