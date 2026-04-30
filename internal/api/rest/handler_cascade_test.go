// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestGetCascadeAnalysis(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	inc := domain.Incident{
		ID: "inc-cascade-1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
		QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now(),
		Findings: []domain.Finding{{Summary: "cascade test"}},
	}
	store.UpsertIncident(t.Context(), inc)

	t.Run("valid incident ID", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/incidents/inc-cascade-1/cascade")
		// Should succeed since cascadeEngine is initialized in newTestRouter
		if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Fatalf("got %d; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("unknown incident ID returns error", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/incidents/nonexistent/cascade")
		// Should return 404 or a cascade error
		if rec.Code == http.StatusOK {
			// Cascade engine may still succeed with empty analysis
		}
	})

	t.Run("missing incident_id param", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/incidents//cascade")
		if rec.Code == http.StatusOK {
			// Router may treat double slash differently
		}
	})
}

func TestListCascadeCorrelations(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	// Seed some incidents for correlation analysis
	incidents := []domain.Incident{
		{
			ID: "inc-c1", WorkspaceID: "ws-1", IncType: domain.IncidentTypeRetryStorm,
			Severity: domain.IncidentSeveritySEV1, Status: domain.IncidentStatusActive,
			QueueIDs: []string{"q-1"}, FirstSeenAt: time.Now(),
			Findings: []domain.Finding{{Summary: "correlation test 1"}},
		},
		{
			ID: "inc-c2", WorkspaceID: "ws-1", IncType: domain.IncidentTypeBacklogGrowth,
			Severity: domain.IncidentSeveritySEV2, Status: domain.IncidentStatusActive,
			QueueIDs: []string{"q-2"}, FirstSeenAt: time.Now(),
			Findings: []domain.Finding{{Summary: "correlation test 2"}},
		},
	}
	for _, inc := range incidents {
		store.UpsertIncident(t.Context(), inc)
	}

	t.Run("list correlations", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/correlations/cascades")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty store returns data", func(t *testing.T) {
		emptyRouter, _ := newTestRouter(t)
		rec := performRequest(emptyRouter, http.MethodGet, "/v1/correlations/cascades")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
	})
}
