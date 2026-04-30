// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

import (
	"os"
	"testing"
)

func TestApplyEnvOverrides(t *testing.T) {
	cfg := Default()

	t.Setenv("WG_SERVER_HTTP_ADDR", ":9090")
	t.Setenv("WG_DATABASE_DRIVER", "postgres")
	t.Setenv("WG_DATABASE_DSN", "postgres://localhost/test")
	t.Setenv("WG_LOG_LEVEL", "debug")
	t.Setenv("WG_DEV_MODE", "true")
	t.Setenv("WG_ADAPTERS_SIDEKIQ_ENABLED", "false")
	t.Setenv("WG_SERVER_CORS_ORIGINS", "http://a.com,http://b.com")

	applyEnvOverrides(cfg)

	if cfg.Server.HTTPAddr != ":9090" {
		t.Errorf("HTTPAddr = %q, want %q", cfg.Server.HTTPAddr, ":9090")
	}
	if cfg.Database.Driver != "postgres" {
		t.Errorf("Driver = %q, want %q", cfg.Database.Driver, "postgres")
	}
	if cfg.Database.DSN != "postgres://localhost/test" {
		t.Errorf("DSN = %q, want %q", cfg.Database.DSN, "postgres://localhost/test")
	}
	if cfg.Log.Level != "debug" {
		t.Errorf("Level = %q, want %q", cfg.Log.Level, "debug")
	}
	if !cfg.Server.DevMode {
		t.Error("DevMode should be true")
	}
	if cfg.Adapters.Sidekiq.Enabled {
		t.Error("Sidekiq.Enabled should be false")
	}
	if len(cfg.Server.CORSOrigins) != 2 || cfg.Server.CORSOrigins[0] != "http://a.com" {
		t.Errorf("CORSOrigins = %v, want [http://a.com http://b.com]", cfg.Server.CORSOrigins)
	}
}

func TestApplyEnvOverridesNoOp(t *testing.T) {
	cfg := Default()
	// Ensure no WG_ env vars are set
	for _, key := range []string{"WG_SERVER_HTTP_ADDR", "WG_DATABASE_DRIVER", "WG_DEV_MODE"} {
		os.Unsetenv(key)
	}

	original := Default()
	applyEnvOverrides(cfg)

	if cfg.Server.HTTPAddr != original.Server.HTTPAddr {
		t.Errorf("HTTPAddr changed without env var set")
	}
	if cfg.Database.Driver != original.Database.Driver {
		t.Errorf("Driver changed without env var set")
	}
}
