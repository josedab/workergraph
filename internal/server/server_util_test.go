// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"log/slog"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/config"
)

func TestParseInterval(t *testing.T) {
	tests := []struct {
		raw     string
		want    time.Duration
		wantErr bool
	}{
		{"", 15 * time.Second, false},
		{"10s", 10 * time.Second, false},
		{"5m", 5 * time.Minute, false},
		{"1h30m", 90 * time.Minute, false},
		{"invalid", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			got, err := parseInterval(tt.raw)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		raw  string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"unknown", slog.LevelInfo},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			if got := parseLevel(tt.raw); got != tt.want {
				t.Errorf("parseLevel(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestMaskDSN(t *testing.T) {
	tests := []struct {
		dsn  string
		want string
	}{
		{"postgres://user:pass@localhost:5432/db", "***@localhost:5432/db"},
		{"user:pass@host/db", "***@host/db"},
		{"no-at-sign", "***"},
		{"", "***"},
	}

	for _, tt := range tests {
		t.Run(tt.dsn, func(t *testing.T) {
			t.Parallel()
			if got := maskDSN(tt.dsn); got != tt.want {
				t.Errorf("maskDSN(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestAdapterNames(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		names := adapterNames(nil)
		if len(names) != 0 {
			t.Errorf("got %v, want empty", names)
		}
	})
}

func TestBuildSharedMiddleware(t *testing.T) {
	t.Run("without API key", func(t *testing.T) {
		cfg := config.Default()
		mw := buildSharedMiddleware(cfg, nil)
		if len(mw) < 5 {
			t.Errorf("expected at least 5 middleware, got %d", len(mw))
		}
	})

	t.Run("with API key", func(t *testing.T) {
		cfg := config.Default()
		cfg.Server.APIKey = "test-key"
		mw := buildSharedMiddleware(cfg, nil)
		// Should have the 5 base + API key auth
		if len(mw) < 6 {
			t.Errorf("expected at least 6 middleware, got %d", len(mw))
		}
	})

	t.Run("with rate limit", func(t *testing.T) {
		cfg := config.Default()
		cfg.Server.RateLimit = 100
		mw := buildSharedMiddleware(cfg, nil)
		if len(mw) < 6 {
			t.Errorf("expected at least 6 middleware, got %d", len(mw))
		}
	})
}
