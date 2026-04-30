// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package middleware provides HTTP middleware for logging, recovery, CORS, rate limiting, and authentication.
package middleware

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Logger is HTTP middleware that logs each request's method, path, status code,
// and duration using the default slog logger.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "duration", time.Since(started))
	})
}

// CORS returns middleware that handles Cross-Origin Resource Sharing for the
// given list of allowed origins. Pass "*" to allow all origins.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	allowAll := false
	for _, origin := range origins {
		if origin == "*" {
			allowAll = true
		}
		allowed[origin] = struct{}{}
	}
	if !allowAll && len(origins) == 0 {
		slog.Warn("CORS: no origins configured, cross-origin requests will be rejected")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			switch {
			case allowAll:
				w.Header().Set("Access-Control-Allow-Origin", "*")
			case origin != "":
				if _, ok := allowed[origin]; ok {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
				}
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-Request-ID")
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")

			if strings.EqualFold(r.Method, http.MethodOptions) {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// Recovery is HTTP middleware that catches panics in downstream handlers,
// logs the error, and returns a 500 Internal Server Error response.
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("panic recovered", "error", recovered)
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// RequestID is HTTP middleware that assigns a unique request ID to each request
// and sets it in the X-Request-ID response header.
func RequestID(next http.Handler) http.Handler {
	return chimiddleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requestID := chimiddleware.GetReqID(r.Context()); requestID != "" {
			w.Header().Set("X-Request-ID", requestID)
		}
		next.ServeHTTP(w, r)
	}))
}

// SecurityHeaders adds standard security headers to every response.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}

// APIKeyAuth validates requests using an API key from the Authorization header
// or X-API-Key header. Requests to exempt paths (e.g., /health) skip auth.
func APIKeyAuth(apiKey string, exemptPaths ...string) func(http.Handler) http.Handler {
	exempt := make(map[string]struct{}, len(exemptPaths))
	for _, p := range exemptPaths {
		exempt[p] = struct{}{}
	}
	keyBytes := []byte(apiKey)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := exempt[r.URL.Path]; ok {
				next.ServeHTTP(w, r)
				return
			}

			provided := extractAPIKey(r)
			if provided == "" {
				http.Error(w, `{"code":401,"message":"missing API key"}`, http.StatusUnauthorized)
				return
			}
			if subtle.ConstantTimeCompare([]byte(provided), keyBytes) != 1 {
				http.Error(w, `{"code":401,"message":"invalid API key"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractAPIKey(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return key
	}
	auth := r.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	return ""
}

// RateLimiter implements a simple per-IP token-bucket rate limiter.
// It uses r.RemoteAddr by default. To trust X-Forwarded-For behind a
// known reverse proxy, pass the proxy IPs/CIDRs via trustedProxies.
//
// A background goroutine is started to clean up stale visitor entries every
// 5 minutes. By default it uses context.Background and runs until process
// exit. Pass WithContext(ctx) to tie the goroutine's lifetime to a
// cancellable context so it terminates cleanly on shutdown.
func RateLimiter(requestsPerMinute int, opts ...RateLimiterOption) func(http.Handler) http.Handler {
	cfg := rateLimiterConfig{}
	for _, opt := range opts {
		opt(&cfg)
	}

	type visitor struct {
		tokens   float64
		lastSeen time.Time
	}

	var mu sync.Mutex
	visitors := make(map[string]*visitor)
	rate := float64(requestsPerMinute) / 60.0 // tokens per second
	burst := float64(requestsPerMinute)

	ctx := cfg.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	// Background cleanup of stale entries
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered in rate limiter cleanup goroutine", "error", r)
			}
		}()
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mu.Lock()
				for ip, v := range visitors {
					if time.Since(v.lastSeen) > 5*time.Minute {
						delete(visitors, ip)
					}
				}
				mu.Unlock()
			}
		}
	}()

	trustedSet := make(map[string]struct{}, len(cfg.trustedProxies))
	for _, p := range cfg.trustedProxies {
		trustedSet[p] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			// Only trust X-Forwarded-For when the request comes from a known proxy
			if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" && len(trustedSet) > 0 {
				remoteHost := stripPort(r.RemoteAddr)
				if _, trusted := trustedSet[remoteHost]; trusted {
					ip = strings.TrimSpace(strings.Split(forwarded, ",")[0])
				}
			}
			ip = stripPort(strings.TrimSpace(ip))

			mu.Lock()
			v, exists := visitors[ip]
			now := time.Now()
			if !exists {
				v = &visitor{tokens: burst, lastSeen: now}
				visitors[ip] = v
			}

			elapsed := now.Sub(v.lastSeen).Seconds()
			v.tokens += elapsed * rate
			if v.tokens > burst {
				v.tokens = burst
			}
			v.lastSeen = now

			if v.tokens < 1.0 {
				mu.Unlock()
				w.Header().Set("Retry-After", "60")
				http.Error(w, `{"code":429,"message":"rate limit exceeded"}`, http.StatusTooManyRequests)
				return
			}
			v.tokens -= 1.0
			mu.Unlock()

			next.ServeHTTP(w, r)
		})
	}
}

type rateLimiterConfig struct {
	trustedProxies []string
	ctx            context.Context
}

// RateLimiterOption configures the rate limiter.
type RateLimiterOption func(*rateLimiterConfig)

// WithTrustedProxies allows X-Forwarded-For from the given proxy addresses.
func WithTrustedProxies(proxies []string) RateLimiterOption {
	return func(c *rateLimiterConfig) { c.trustedProxies = proxies }
}

// WithContext enables graceful shutdown of the cleanup goroutine.
func WithContext(ctx context.Context) RateLimiterOption {
	return func(c *rateLimiterConfig) { c.ctx = ctx }
}

func stripPort(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
