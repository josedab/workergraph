// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package bootstrap

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/config"
)

func TestNewApp_DefaultConfig(t *testing.T) {
	t.Parallel()
	app, err := NewApp(nil)
	if err != nil {
		t.Fatalf("NewApp(nil) returned error: %v", err)
	}
	if app.Config == nil {
		t.Fatal("expected non-nil config")
	}
	if app.EventBus == nil {
		t.Fatal("expected non-nil event bus")
	}
	if app.Registry == nil {
		t.Fatal("expected non-nil registry")
	}
	if app.Stores.Queues == nil {
		t.Fatal("expected non-nil queue store")
	}
}

func TestNewApp_ExplicitConfig(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	app, err := NewApp(cfg)
	if err != nil {
		t.Fatalf("NewApp returned error: %v", err)
	}
	if app.Config != cfg {
		t.Fatal("expected config to match")
	}
}

func TestApp_StartAndShutdown(t *testing.T) {
	t.Parallel()
	app, err := NewApp(nil)
	if err != nil {
		t.Fatalf("NewApp returned error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	cancel()
	if err := app.Shutdown(); err != nil {
		t.Fatalf("Shutdown returned error: %v", err)
	}
}
