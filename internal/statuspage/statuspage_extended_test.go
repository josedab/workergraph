// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package statuspage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestQueueToComponentStatus_Healthy(t *testing.T) {
	s := queueToComponentStatus(domain.Queue{Status: domain.QueueStatusHealthy, RiskScore: 0.3})
	if s != ComponentStatusOperational {
		t.Fatalf("expected operational, got %s", s)
	}
}

func TestQueueToComponentStatus_HealthyHighRisk(t *testing.T) {
	s := queueToComponentStatus(domain.Queue{Status: domain.QueueStatusHealthy, RiskScore: 0.8})
	if s != ComponentStatusDegraded {
		t.Fatalf("expected degraded for high risk, got %s", s)
	}
}

func TestQueueToComponentStatus_Degraded(t *testing.T) {
	s := queueToComponentStatus(domain.Queue{Status: domain.QueueStatusDegraded})
	if s != ComponentStatusDegraded {
		t.Fatalf("expected degraded, got %s", s)
	}
}

func TestQueueToComponentStatus_Stalled(t *testing.T) {
	s := queueToComponentStatus(domain.Queue{Status: domain.QueueStatusStalled})
	if s != ComponentStatusMajorOutage {
		t.Fatalf("expected major_outage, got %s", s)
	}
}

func TestQueueToComponentStatus_Unknown(t *testing.T) {
	s := queueToComponentStatus(domain.Queue{Status: domain.QueueStatusUnknown})
	if s != ComponentStatusOperational {
		t.Fatalf("expected operational for unknown, got %s", s)
	}
}

func TestWidgetHandler_ValidPage(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{Title: "Test Status"})
	gen.SetAllowedOrigins([]string{"https://example.com"})

	handler := gen.WidgetHandler("main")
	req := httptest.NewRequest(http.MethodGet, "/widget", nil)
	req.Header.Set("Origin", "https://example.com")
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://example.com" {
		t.Fatal("expected CORS header to echo origin")
	}

	var widget WidgetData
	json.NewDecoder(rec.Body).Decode(&widget)
	if widget.Title != "Test Status" {
		t.Fatalf("expected Test Status, got %s", widget.Title)
	}
	if widget.Type != "health" {
		t.Fatalf("expected default type health, got %s", widget.Type)
	}
}

func TestWidgetHandler_UnknownPage(t *testing.T) {
	gen := NewGenerator(nil, nil)
	handler := gen.WidgetHandler("nonexistent")

	req := httptest.NewRequest(http.MethodGet, "/widget", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestWidgetHandler_OPTIONS(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})

	handler := gen.WidgetHandler("main")
	req := httptest.NewRequest(http.MethodOptions, "/widget", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
}

func TestWidgetHandler_TypeParam(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})

	handler := gen.WidgetHandler("main")
	req := httptest.NewRequest(http.MethodGet, "/widget?type=badge", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	var widget WidgetData
	json.NewDecoder(rec.Body).Decode(&widget)
	if widget.Type != "badge" {
		t.Fatalf("expected badge, got %s", widget.Type)
	}
}

func TestGetPage_UnknownPage(t *testing.T) {
	gen := NewGenerator(nil, nil)
	_, err := gen.GetPage("nonexistent")
	if err == nil {
		t.Fatal("expected error for unknown page")
	}
}

func TestListSubscribers_Empty(t *testing.T) {
	gen := NewGenerator(nil, nil)
	gen.CreatePage("main", StatusPageConfig{})
	subs := gen.ListSubscribers("main")
	if len(subs) != 0 {
		t.Fatalf("expected 0 subscribers, got %d", len(subs))
	}
}

func TestRefreshPage_UpdatesComponents(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "orders", Status: domain.QueueStatusDegraded})

	gen := NewGenerator(store.Queues(), store.Incidents())
	gen.CreatePage("main", StatusPageConfig{Title: "Test"})
	gen.AddComponent("main", StatusComponent{ID: "api", Name: "API", QueueIDs: []string{"q1"}})

	page, err := gen.RefreshPage(ctx, "main")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if page.Components[0].Status != ComponentStatusDegraded {
		t.Fatalf("expected degraded, got %s", page.Components[0].Status)
	}
	if page.OverallStatus != ComponentStatusDegraded {
		t.Fatalf("expected overall degraded, got %s", page.OverallStatus)
	}
}

func TestRefreshPage_ComputesWorstStatus(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()

	store.UpsertQueue(ctx, domain.Queue{ID: "q1", Status: domain.QueueStatusHealthy})
	store.UpsertQueue(ctx, domain.Queue{ID: "q2", Status: domain.QueueStatusStalled})

	gen := NewGenerator(store.Queues(), store.Incidents())
	gen.CreatePage("main", StatusPageConfig{})
	gen.AddComponent("main", StatusComponent{ID: "c1", QueueIDs: []string{"q1"}})
	gen.AddComponent("main", StatusComponent{ID: "c2", QueueIDs: []string{"q2"}})

	page, _ := gen.RefreshPage(ctx, "main")
	if page.OverallStatus != ComponentStatusMajorOutage {
		t.Fatalf("expected major_outage, got %s", page.OverallStatus)
	}
}

func TestQueueToComponentStatus_Draining(t *testing.T) {
	// Unknown/unrecognized status defaults to operational
	s := queueToComponentStatus(domain.Queue{Status: "draining"})
	if s != ComponentStatusOperational {
		t.Fatalf("expected operational for unrecognized status, got %s", s)
	}
}
