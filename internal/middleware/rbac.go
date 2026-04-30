// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
)

type contextKey string

const (
	roleContextKey      contextKey = "auth_role"
	apiKeyContextKey    contextKey = "auth_api_key"
)

// APIKeyContextKey is exported for test helpers that need to inject API keys into context.
var APIKeyContextKey = apiKeyContextKey

// RBACAuth validates API keys against the key store and enforces role-based
// access control. Requests to exempt paths skip auth entirely.
func RBACAuth(keyStore *auth.KeyStore, exemptPaths ...string) func(http.Handler) http.Handler {
	exempt := make(map[string]struct{}, len(exemptPaths))
	for _, p := range exemptPaths {
		exempt[p] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Check exempt paths
			for path := range exempt {
				if r.URL.Path == path || strings.HasPrefix(r.URL.Path, path+"/") {
					next.ServeHTTP(w, r)
					return
				}
			}

			rawKey := extractAPIKey(r)
			if rawKey == "" {
				http.Error(w, `{"code":401,"message":"missing API key"}`, http.StatusUnauthorized)
				return
			}

			apiKey, err := keyStore.ValidateKey(r.Context(), rawKey)
			if err != nil {
				http.Error(w, `{"code":401,"message":"invalid API key"}`, http.StatusUnauthorized)
				return
			}

			if !auth.CheckPermission(apiKey.Role, r.Method, r.URL.Path) {
				slog.Warn("rbac: denied unmatched route", "role", apiKey.Role, "method", r.Method, "path", r.URL.Path)
				http.Error(w, `{"code":403,"message":"insufficient permissions"}`, http.StatusForbidden)
				return
			}

			if apiKey.WorkspaceID == "" && apiKey.Role != domain.RoleAdmin {
				http.Error(w, `{"code":403,"message":"API key must be scoped to a workspace"}`, http.StatusForbidden)
				return
			}

			ctx := context.WithValue(r.Context(), roleContextKey, apiKey.Role)
			ctx = context.WithValue(ctx, apiKeyContextKey, apiKey)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetRole returns the authenticated role from the request context.
func GetRole(ctx context.Context) string {
	if role, ok := ctx.Value(roleContextKey).(string); ok {
		return role
	}
	return ""
}

// GetAPIKey returns the authenticated API key from the request context.
func GetAPIKey(ctx context.Context) *auth.APIKey {
	if key, ok := ctx.Value(apiKeyContextKey).(*auth.APIKey); ok {
		return key
	}
	return nil
}
