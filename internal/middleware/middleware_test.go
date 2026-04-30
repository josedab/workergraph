// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/workergraph/workergraph/internal/middleware"
)

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
})

func TestCORS(t *testing.T) {
	tests := []struct {
		name           string
		origins        []string
		requestOrigin  string
		method         string
		wantAllowAll   bool
		wantOriginSet  bool
		wantStatus     int
	}{
		{
			name:          "wildcard allows any origin",
			origins:       []string{"*"},
			requestOrigin: "https://example.com",
			method:        http.MethodGet,
			wantAllowAll:  true,
			wantOriginSet: true,
			wantStatus:    http.StatusOK,
		},
		{
			name:          "specific origin allowed",
			origins:       []string{"https://app.example.com"},
			requestOrigin: "https://app.example.com",
			method:        http.MethodGet,
			wantOriginSet: true,
			wantStatus:    http.StatusOK,
		},
		{
			name:          "unmatched origin not set",
			origins:       []string{"https://app.example.com"},
			requestOrigin: "https://evil.com",
			method:        http.MethodGet,
			wantOriginSet: false,
			wantStatus:    http.StatusOK,
		},
		{
			name:          "preflight returns 204",
			origins:       []string{"*"},
			requestOrigin: "https://example.com",
			method:        http.MethodOptions,
			wantAllowAll:  true,
			wantOriginSet: true,
			wantStatus:    http.StatusNoContent,
		},
		{
			name:          "no origins configured rejects cross-origin",
			origins:       []string{},
			requestOrigin: "https://example.com",
			method:        http.MethodGet,
			wantOriginSet: false,
			wantStatus:    http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := middleware.CORS(tt.origins)(okHandler)
			req := httptest.NewRequest(tt.method, "/test", nil)
			if tt.requestOrigin != "" {
				req.Header.Set("Origin", tt.requestOrigin)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			acao := rec.Header().Get("Access-Control-Allow-Origin")
			if tt.wantAllowAll && acao != "*" {
				t.Errorf("Access-Control-Allow-Origin = %q, want *", acao)
			}
			if tt.wantOriginSet && !tt.wantAllowAll && acao != tt.requestOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", acao, tt.requestOrigin)
			}
			if !tt.wantOriginSet && !tt.wantAllowAll && acao != "" {
				t.Errorf("Access-Control-Allow-Origin should be empty, got %q", acao)
			}
		})
	}
}

func TestRecovery(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.Handler
		wantStatus int
	}{
		{
			name:       "normal request passes through",
			handler:    okHandler,
			wantStatus: http.StatusOK,
		},
		{
			name: "panic is recovered",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				panic("test panic")
			}),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := middleware.Recovery(tt.handler)
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestAPIKeyAuth(t *testing.T) {
	const validKey = "test-secret-key"

	tests := []struct {
		name       string
		path       string
		apiKey     string
		header     string
		headerVal  string
		wantStatus int
	}{
		{
			name:       "valid key via X-API-Key",
			path:       "/v1/queues",
			header:     "X-API-Key",
			headerVal:  validKey,
			wantStatus: http.StatusOK,
		},
		{
			name:       "valid key via Bearer",
			path:       "/v1/queues",
			header:     "Authorization",
			headerVal:  "Bearer " + validKey,
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing key returns 401",
			path:       "/v1/queues",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid key returns 401",
			path:       "/v1/queues",
			header:     "X-API-Key",
			headerVal:  "wrong-key",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "exempt path skips auth",
			path:       "/health",
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := middleware.APIKeyAuth(validKey, "/health")(okHandler)
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.header != "" {
				req.Header.Set(tt.header, tt.headerVal)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestRateLimiter(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tests := []struct {
		name       string
		rpm        int
		requests   int
		wantLast   int
	}{
		{
			name:     "allows requests within limit",
			rpm:      10,
			requests: 5,
			wantLast: http.StatusOK,
		},
		{
			name:     "blocks requests exceeding limit",
			rpm:      2,
			requests: 5,
			wantLast: http.StatusTooManyRequests,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handler := middleware.RateLimiter(tt.rpm, middleware.WithContext(ctx))(okHandler)
			var lastCode int
			for i := 0; i < tt.requests; i++ {
				req := httptest.NewRequest(http.MethodGet, "/test", nil)
				req.RemoteAddr = tt.name + ":1234"
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				lastCode = rec.Code
			}
			if lastCode != tt.wantLast {
				t.Errorf("last status = %d, want %d", lastCode, tt.wantLast)
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	handler := middleware.SecurityHeaders(okHandler)
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	expectedHeaders := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":       "DENY",
		"Referrer-Policy":       "strict-origin-when-cross-origin",
	}

	for header, want := range expectedHeaders {
		got := rec.Header().Get(header)
		if got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestRequestID(t *testing.T) {
	handler := middleware.RequestID(okHandler)
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rid := rec.Header().Get("X-Request-ID"); rid == "" {
		t.Error("expected X-Request-ID header to be set")
	}
}

func TestLogger(t *testing.T) {
	handler := middleware.Logger(okHandler)
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}
