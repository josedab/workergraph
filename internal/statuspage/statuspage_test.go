// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package statuspage

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestGenerator_CreatePage(t *testing.T) {
	store := memory.NewStore()
	gen := NewGenerator(store.Queues(), store.Incidents())

	page, err := gen.CreatePage("main", StatusPageConfig{Title: "Acme Status", PrimaryColor: "#0066ff"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if page.Title != "Acme Status" {
		t.Fatal("title mismatch")
	}
	if page.OverallStatus != ComponentStatusOperational {
		t.Fatal("expected operational status")
	}
}

func TestGenerator_CreatePageValidation(t *testing.T) {
	gen := NewGenerator(nil, nil)
	_, err := gen.CreatePage("", StatusPageConfig{})
	if err == nil {
		t.Fatal("expected error for empty ID")
	}
}

func TestGenerator_AddComponent(t *testing.T) {
	store := memory.NewStore()
	gen := NewGenerator(store.Queues(), store.Incidents())
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})

	err := gen.AddComponent("main", StatusComponent{
		ID: "api", Name: "API", QueueIDs: []string{"q1"},
	})
	if err != nil {
		t.Fatalf("add component: %v", err)
	}

	page, _ := gen.GetPage("main")
	if len(page.Components) != 1 {
		t.Fatalf("expected 1 component, got %d", len(page.Components))
	}
}

func TestGenerator_RefreshPage(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()

	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusHealthy}))
	require.NoError(t, store.UpsertQueue(ctx, domain.Queue{ID: "q2", Name: "payments", Status: domain.QueueStatusStalled}))

	gen := NewGenerator(store.Queues(), store.Incidents())
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})
	gen.AddComponent("main", StatusComponent{ID: "orders", Name: "Orders", QueueIDs: []string{"q1"}})
	gen.AddComponent("main", StatusComponent{ID: "payments", Name: "Payments", QueueIDs: []string{"q2"}})

	page, err := gen.RefreshPage(ctx, "main")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if page.Components[0].Status != ComponentStatusOperational {
		t.Fatalf("orders should be operational, got %s", page.Components[0].Status)
	}
	if page.Components[1].Status != ComponentStatusMajorOutage {
		t.Fatalf("payments should be major_outage, got %s", page.Components[1].Status)
	}
	if page.OverallStatus != ComponentStatusMajorOutage {
		t.Fatalf("overall should be major_outage, got %s", page.OverallStatus)
	}
}

func TestGenerator_Subscribe(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})

	sub, err := gen.Subscribe("main", "email", "user@example.com")
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if sub.Type != "email" {
		t.Fatal("type mismatch")
	}

	subs := gen.ListSubscribers("main")
	if len(subs) != 1 {
		t.Fatalf("expected 1 subscriber, got %d", len(subs))
	}

	// Webhook should be auto-verified
	wh, _ := gen.Subscribe("main", "webhook", "https://example.com/hook")
	if !wh.Verified {
		t.Fatal("webhook should be auto-verified")
	}
}

func TestGenerator_SubscribeValidation(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})

	_, err := gen.Subscribe("main", "email", "")
	if err == nil {
		t.Fatal("expected error for empty target")
	}

	_, err = gen.Subscribe("nonexistent", "email", "user@example.com")
	if err == nil {
		t.Fatal("expected error for nonexistent page")
	}
}

func TestStatusSeverity(t *testing.T) {
	if statusSeverity(ComponentStatusOperational) >= statusSeverity(ComponentStatusDegraded) {
		t.Fatal("degraded should be more severe than operational")
	}
	if statusSeverity(ComponentStatusDegraded) >= statusSeverity(ComponentStatusMajorOutage) {
		t.Fatal("major outage should be more severe than degraded")
	}
}
