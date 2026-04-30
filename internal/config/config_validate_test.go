// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if cfg.Server.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.Server.HTTPAddr)
	}
	if cfg.Database.Driver != "memory" {
		t.Errorf("Driver = %q, want memory", cfg.Database.Driver)
	}
	if cfg.Log.Level != "info" {
		t.Errorf("Level = %q, want info", cfg.Log.Level)
	}
	if cfg.Log.Format != "text" {
		t.Errorf("Format = %q, want text", cfg.Log.Format)
	}
	if !cfg.Adapters.Sidekiq.Enabled {
		t.Error("Sidekiq should be enabled by default")
	}
	if !cfg.Adapters.Celery.Enabled {
		t.Error("Celery should be enabled by default")
	}
	if !cfg.Adapters.BullMQ.Enabled {
		t.Error("BullMQ should be enabled by default")
	}
}

func TestValidate(t *testing.T) {
	t.Run("valid config", func(t *testing.T) {
		cfg := Default()
		if err := cfg.Validate(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid database driver", func(t *testing.T) {
		cfg := Default()
		cfg.Database.Driver = "mysql"
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for invalid driver")
		}
	})

	t.Run("invalid log level", func(t *testing.T) {
		cfg := Default()
		cfg.Log.Level = "verbose"
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for invalid log level")
		}
	})

	t.Run("invalid log format", func(t *testing.T) {
		cfg := Default()
		cfg.Log.Format = "xml"
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for invalid log format")
		}
	})

	t.Run("bad poll interval", func(t *testing.T) {
		cfg := Default()
		cfg.Adapters.Sidekiq.PollInterval = "not-a-duration"
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error for bad poll interval")
		}
	})

	t.Run("multiple errors", func(t *testing.T) {
		cfg := Default()
		cfg.Database.Driver = "mysql"
		cfg.Log.Level = "verbose"
		err := cfg.Validate()
		if err == nil {
			t.Fatal("expected validation errors")
		}
	})
}

func TestParsePollInterval(t *testing.T) {
	t.Run("empty defaults to 15s", func(t *testing.T) {
		d, err := parsePollInterval("")
		if err != nil || d != 15*1e9 {
			t.Errorf("got %v, %v; want 15s, nil", d, err)
		}
	})

	t.Run("valid duration", func(t *testing.T) {
		d, err := parsePollInterval("30s")
		if err != nil || d != 30*1e9 {
			t.Errorf("got %v, %v; want 30s, nil", d, err)
		}
	})

	t.Run("negative duration", func(t *testing.T) {
		_, err := parsePollInterval("-5s")
		if err == nil {
			t.Fatal("expected error for negative duration")
		}
	})

	t.Run("invalid string", func(t *testing.T) {
		_, err := parsePollInterval("abc")
		if err == nil {
			t.Fatal("expected error for invalid string")
		}
	})
}

func TestLoad(t *testing.T) {
	t.Run("valid YAML", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		os.WriteFile(path, []byte(`
server:
  http_addr: ":9090"
database:
  driver: memory
log:
  level: debug
  format: json
adapters:
  sidekiq:
    enabled: false
  celery:
    enabled: false
  bullmq:
    enabled: false
`), 0644)

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.HTTPAddr != ":9090" {
			t.Errorf("HTTPAddr = %q, want :9090", cfg.Server.HTTPAddr)
		}
		if cfg.Log.Level != "debug" {
			t.Errorf("Level = %q, want debug", cfg.Log.Level)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := Load("/nonexistent/path/config.yaml")
		if err == nil {
			t.Fatal("expected error for missing file")
		}
	})

	t.Run("invalid YAML", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "bad.yaml")
		os.WriteFile(path, []byte(":\n  invalid: [yaml"), 0644)
		_, err := Load(path)
		if err == nil {
			t.Fatal("expected error for invalid YAML")
		}
	})

	t.Run("missing fields with defaults", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "minimal.yaml")
		os.WriteFile(path, []byte(`
database:
  driver: memory
adapters:
  sidekiq:
    enabled: false
  celery:
    enabled: false
  bullmq:
    enabled: false
`), 0644)

		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.HTTPAddr != ":8080" {
			t.Errorf("HTTPAddr = %q, should default to :8080", cfg.Server.HTTPAddr)
		}
		if cfg.Log.Level != "info" {
			t.Errorf("Level = %q, should default to info", cfg.Log.Level)
		}
	})

	t.Run("env overrides", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		os.WriteFile(path, []byte(`
database:
  driver: memory
adapters:
  sidekiq:
    enabled: false
  celery:
    enabled: false
  bullmq:
    enabled: false
`), 0644)

		t.Setenv("WG_SERVER_HTTP_ADDR", ":7777")
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.HTTPAddr != ":7777" {
			t.Errorf("HTTPAddr = %q, want :7777 from env", cfg.Server.HTTPAddr)
		}
	})

	t.Run("validation runs after loading", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "invalid.yaml")
		os.WriteFile(path, []byte(`
database:
  driver: mysql
adapters:
  sidekiq:
    enabled: false
  celery:
    enabled: false
  bullmq:
    enabled: false
`), 0644)

		_, err := Load(path)
		if err == nil {
			t.Fatal("expected validation error for invalid driver")
		}
	})
}
