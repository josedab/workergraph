// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/config"
)

// --- parseInterval edge cases ---

func TestParseInterval_ZeroDuration(t *testing.T) {
	t.Parallel()
	d, err := parseInterval("0s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d != 0 {
		t.Errorf("expected 0, got %v", d)
	}
}

func TestParseInterval_LargeValue(t *testing.T) {
	t.Parallel()
	d, err := parseInterval("24h")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Hours() != 24 {
		t.Errorf("expected 24h, got %v", d)
	}
}

// --- parseLevel edge cases ---

func TestParseLevel_CaseInsensitive(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected string
	}{
		{"DEBUG", "DEBUG"},
		{"Debug", "DEBUG"},
		{"WARN", "WARN"},
		{"Warning", "WARN"},
		{"WARNING", "WARN"},
		{"ERROR", "ERROR"},
		{"Error", "ERROR"},
		{"info", "INFO"},
		{"unknown", "INFO"}, // default
		{"", "INFO"},
	}
	for _, tt := range tests {
		level := parseLevel(tt.input)
		if level.String() != tt.expected {
			t.Errorf("parseLevel(%q) = %v, want %v", tt.input, level.String(), tt.expected)
		}
	}
}

// --- maskDSN tests ---

func TestMaskDSN_WithPassword(t *testing.T) {
	t.Parallel()
	masked := maskDSN("postgres://user:secret@localhost:5432/db")
	if masked != "***@localhost:5432/db" {
		t.Errorf("expected ***@localhost:5432/db, got %q", masked)
	}
}

func TestMaskDSN_NoAtSign(t *testing.T) {
	t.Parallel()
	masked := maskDSN("localhost:5432")
	if masked != "***" {
		t.Errorf("expected ***, got %q", masked)
	}
}

func TestMaskDSN_EmptyString(t *testing.T) {
	t.Parallel()
	masked := maskDSN("")
	if masked != "***" {
		t.Errorf("expected ***, got %q", masked)
	}
}

func TestMaskDSN_MultipleAtSigns(t *testing.T) {
	t.Parallel()
	masked := maskDSN("user:p@ss@host:5432/db")
	if masked != "***@ss@host:5432/db" {
		t.Errorf("expected ***@ss@host:5432/db, got %q", masked)
	}
}

// --- safeGo tests ---

func TestSafeGo_PanicRecovery_Wiring(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	safeGo("test-panic", func() {
		defer close(done)
		panic("test panic")
	})

	select {
	case <-done:
		// If done is closed, the goroutine ran to completion (panic was recovered)
	}
}

func TestSafeGo_NormalFunction_Wiring(t *testing.T) {
	t.Parallel()
	result := make(chan int, 1)
	safeGo("test-normal", func() {
		result <- 42
	})
	if got := <-result; got != 42 {
		t.Errorf("expected 42, got %d", got)
	}
}

// --- buildSharedMiddleware tests ---

func TestBuildSharedMiddleware_MinimalConfig(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	mw := buildSharedMiddleware(cfg, nil)

	// Should have at least Logger, Recovery, SecurityHeaders, CORS, RequestID
	if len(mw) < 5 {
		t.Errorf("expected at least 5 base middleware, got %d", len(mw))
	}
}

func TestBuildSharedMiddleware_WithRateLimit(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.Server.RateLimit = 100
	mw := buildSharedMiddleware(cfg, nil)

	// Should have base middleware + rate limiter
	if len(mw) < 6 {
		t.Errorf("expected at least 6 middleware with rate limit, got %d", len(mw))
	}
}

func TestBuildSharedMiddleware_WithAPIKey(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.Server.APIKey = "test-key"
	mw := buildSharedMiddleware(cfg, nil)

	if len(mw) < 6 {
		t.Errorf("expected at least 6 middleware with API key, got %d", len(mw))
	}
}

func TestBuildSharedMiddleware_WithAuth(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.Server.Auth.Enabled = true
	ks := auth.NewKeyStore()

	mw := buildSharedMiddleware(cfg, ks)
	if len(mw) < 6 {
		t.Errorf("expected at least 6 middleware with auth, got %d", len(mw))
	}
}

func TestBuildSharedMiddleware_AuthDisabledNilKeyStore(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.Server.Auth.Enabled = true
	// nil keyStore — should not add RBAC middleware
	mw := buildSharedMiddleware(cfg, nil)
	// base middleware only
	if len(mw) < 5 {
		t.Errorf("expected at least 5 middleware, got %d", len(mw))
	}
}

// --- applyMiddleware tests ---

func TestApplyMiddleware_CorrectOrder(t *testing.T) {
	t.Parallel()
	var order []string
	mw1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1")
			next.ServeHTTP(w, r)
		})
	}
	mw2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2")
			next.ServeHTTP(w, r)
		})
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
	})

	wrapped := applyMiddleware(handler, []func(http.Handler) http.Handler{mw1, mw2})
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	// Middleware should execute in order: mw1 → mw2 → handler
	if len(order) != 3 || order[0] != "mw1" || order[1] != "mw2" || order[2] != "handler" {
		t.Errorf("expected [mw1, mw2, handler], got %v", order)
	}
}

func TestApplyMiddleware_EmptySlice(t *testing.T) {
	t.Parallel()
	called := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	wrapped := applyMiddleware(handler, nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	if !called {
		t.Error("expected handler to be called with no middleware")
	}
}
