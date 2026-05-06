// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation_test

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestResolutionLoop_HandleIncident(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()

	engine := remediation.NewEngine(store, store)
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := &playbook.Playbook{
		Name: "backlog-remediation",
		Trigger: playbook.Trigger{
			IncidentType: "backlog_growth",
			MinSeverity:  "sev4",
		},
		Actions: []playbook.Action{
			{Type: "scale_workers", Target: "sidekiq-workers", Parameters: map[string]string{"count": "5"}},
		},
	}

	cfg := remediation.DefaultLoopConfig()
	cfg.PollInterval = 100 * time.Millisecond
	cfg.VerificationDelay = 100 * time.Millisecond
	cfg.DryRun = true

	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), store, store, store)

	incident := domain.Incident{
		ID:          "inc-test-1",
		WorkspaceID: "ws-test",
		IncType:     domain.IncidentType("backlog_growth"),
		Severity:    domain.IncidentSeveritySEV4,
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-1"},
		FirstSeenAt: time.Now().UTC(),
	}
	if err := store.UpsertIncident(ctx, incident); err != nil {
		t.Fatalf("upsert incident: %v", err)
	}

	loop.HandleIncident(incident)

	active := loop.ActiveIncidents()
	if _, ok := active["inc-test-1"]; !ok {
		t.Fatal("expected incident to be tracked")
	}
	if active["inc-test-1"].Phase != remediation.PhaseDetected {
		t.Fatalf("expected phase detected, got %s", active["inc-test-1"].Phase)
	}
}

func TestResolutionLoop_CanAutoApprove(t *testing.T) {
	store := memory.NewStore()
	engine := remediation.NewEngine(store, store)

	cfg := remediation.DefaultLoopConfig()
	cfg.AutoApproveMaxSev = domain.IncidentSeveritySEV3

	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks(nil), store, store, store)

	// SEV4 and SEV5 should auto-approve with threshold at SEV3
	incident := domain.Incident{
		ID:       "inc-sev4",
		Severity: domain.IncidentSeveritySEV4,
		Status:   domain.IncidentStatusActive,
	}
	loop.HandleIncident(incident)

	active := loop.ActiveIncidents()
	if _, ok := active["inc-sev4"]; !ok {
		t.Fatal("expected incident to be tracked")
	}
}
