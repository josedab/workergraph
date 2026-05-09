// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/config"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newWiringTestHandler(s *memory.Store) *rest.Handler {
	return rest.NewHandler(s.Queues(), s.Jobs(), s.Attempts(), s.Workers(), s.WorkerPools(), s.Incidents(), s.Policies(), s.Remediations(), s.Deployments(), s.Owners(), s.Audit(), s.Graph(), adapter.NewRegistry(), nil, nil, nil, nil)
}

func TestBuildRemediationLoop_DisabledByDefault(t *testing.T) {
	cfg := config.Default()
	s := memory.NewStore()
	handler := newWiringTestHandler(s)

	engine, loop, err := buildRemediationLoop(cfg, s.Incidents(), s.Queues(), s.Remediations(), s.Audit(), handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if engine != nil || loop != nil {
		t.Fatal("expected nil engine and loop when remediation is disabled")
	}
}

func TestBuildRemediationLoop_EnabledConstructsLoop(t *testing.T) {
	cfg := config.Default()
	cfg.Remediation.Enabled = true
	s := memory.NewStore()
	handler := newWiringTestHandler(s)

	engine, loop, err := buildRemediationLoop(cfg, s.Incidents(), s.Queues(), s.Remediations(), s.Audit(), handler)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if engine == nil || loop == nil {
		t.Fatal("expected non-nil engine and loop when remediation is enabled")
	}

	// The loop must run and stop cleanly without panicking.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := loop.Run(ctx); err != nil {
		t.Fatalf("loop.Run returned error: %v", err)
	}
}

func TestBuildRemediationLoop_InvalidPollIntervalErrors(t *testing.T) {
	cfg := config.Default()
	cfg.Remediation.Enabled = true
	cfg.Remediation.PollInterval = "not-a-duration"
	s := memory.NewStore()
	handler := newWiringTestHandler(s)

	if _, _, err := buildRemediationLoop(cfg, s.Incidents(), s.Queues(), s.Remediations(), s.Audit(), handler); err == nil {
		t.Fatal("expected error for invalid poll interval")
	}
}
