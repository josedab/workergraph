// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestPlanRemediation(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	// Seed an incident
	inc := domain.Incident{
		ID: "inc-rem-1", WorkspaceID: "ws-1",
		IncType: domain.IncidentTypeRetryStorm, Status: domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
		Findings:    []domain.Finding{{Summary: "high retry rate", EvidenceRefs: []string{"queue:q-1"}}},
	}
	store.UpsertIncident(ctx, inc)

	t.Run("valid plan", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
			"incident_id": "inc-rem-1",
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "high retries"}},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["status"] != "approval_required" {
			t.Fatalf("expected status approval_required, got %v", resp["status"])
		}
		if resp["incident_id"] != "inc-rem-1" {
			t.Fatalf("expected incident_id inc-rem-1, got %v", resp["incident_id"])
		}
	})

	t.Run("missing incident returns 404", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
			"incident_id": "nonexistent",
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "test"}},
			},
		})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing incident_id returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{}},
			},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing requested_actions returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
			"incident_id": "inc-rem-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("malformed JSON returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", "not json{{{")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid action params returns 400", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
			"incident_id": "inc-rem-1",
			"requested_actions": []map[string]interface{}{
				{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"bad_param": "value"}},
			},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

// TestPlanRemediation_EvidenceFromFindings and TestPlanRemediation_StepsAndRollback
// are characterization tests pinning PlanRemediation's current evidence-
// extraction and step/rollback-construction behavior before it is refactored
// into named helper functions (LONG-1). They intentionally assert the exact
// current behavior, including the finding-derived evidence ordering and the
// default fallback evidence string.
func TestPlanRemediation_EvidenceFromFindings(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	inc := domain.Incident{
		ID: "inc-evidence-1", WorkspaceID: "ws-1",
		IncType: domain.IncidentTypeRetryStorm, Status: domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
		Findings: []domain.Finding{
			{Summary: "high retry rate", EvidenceRefs: []string{"queue:q-1", "metric:retry_rate"}},
			{Summary: "", EvidenceRefs: []string{"metric:backlog"}},
		},
	}
	store.UpsertIncident(ctx, inc)

	rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
		"incident_id": "inc-evidence-1",
		"requested_actions": []map[string]interface{}{
			{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "test"}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	evidence, _ := resp["evidence"].([]interface{})
	want := []string{"high retry rate", "queue:q-1", "metric:retry_rate", "metric:backlog"}
	if len(evidence) != len(want) {
		t.Fatalf("evidence = %v, want %v", evidence, want)
	}
	for i, w := range want {
		if evidence[i] != w {
			t.Fatalf("evidence[%d] = %v, want %v", i, evidence[i], w)
		}
	}
}

func TestPlanRemediation_NoFindingsFallsBackToDefaultEvidence(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	inc := domain.Incident{
		ID: "inc-no-findings", WorkspaceID: "ws-1",
		IncType: domain.IncidentTypeRetryStorm, Status: domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
	}
	store.UpsertIncident(ctx, inc)

	rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
		"incident_id": "inc-no-findings",
		"requested_actions": []map[string]interface{}{
			{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "test"}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)
	evidence, _ := resp["evidence"].([]interface{})
	if len(evidence) != 1 || evidence[0] != "requested actions captured from API request" {
		t.Fatalf("expected default fallback evidence, got %v", evidence)
	}
}

func TestPlanRemediation_StepsAndRollbackMatchRequestedActions(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	inc := domain.Incident{
		ID: "inc-steps-1", WorkspaceID: "ws-1",
		IncType: domain.IncidentTypeRetryStorm, Status: domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
		Findings:    []domain.Finding{{Summary: "test"}},
	}
	store.UpsertIncident(ctx, inc)

	rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
		"incident_id": "inc-steps-1",
		"requested_actions": []map[string]interface{}{
			{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "test"}},
			{"type": "scale_worker_pool", "target": "pool-1", "parameters": map[string]interface{}{"desired_capacity": 8, "previous_capacity": 4}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &resp)

	steps, _ := resp["steps"].([]interface{})
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d: %v", len(steps), steps)
	}
	step1 := steps[0].(map[string]interface{})
	if step1["step"] != float64(1) || step1["action"] != "pause_queue" || step1["target"] != "q-1" {
		t.Fatalf("unexpected step 1: %v", step1)
	}
	step2 := steps[1].(map[string]interface{})
	if step2["step"] != float64(2) || step2["action"] != "scale_worker_pool" || step2["target"] != "pool-1" {
		t.Fatalf("unexpected step 2: %v", step2)
	}

	rollback, _ := resp["rollback"].([]interface{})
	if len(rollback) != 2 {
		t.Fatalf("expected 2 rollback entries, got %d: %v", len(rollback), rollback)
	}
}

func TestApproveRemediation(t *testing.T) {
	router, store := newTestRouter(t)
	ctx := context.Background()

	// Seed an incident and create a plan via API
	inc := domain.Incident{
		ID: "inc-approve-1", WorkspaceID: "ws-1",
		IncType: domain.IncidentTypeRetryStorm, Status: domain.IncidentStatusActive,
		FirstSeenAt: time.Now(),
		Findings:    []domain.Finding{{Summary: "test"}},
	}
	store.UpsertIncident(ctx, inc)

	// Create a plan
	rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/plan", map[string]interface{}{
		"incident_id": "inc-approve-1",
		"requested_actions": []map[string]interface{}{
			{"type": "pause_queue", "target": "q-1", "parameters": map[string]interface{}{"reason": "test"}},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var planResp map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &planResp)
	planID, _ := planResp["id"].(string)

	t.Run("approve existing plan", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/"+planID+"/approve", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		var resp map[string]interface{}
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["status"] != "approved" {
			t.Fatalf("expected approved status, got %v", resp["status"])
		}
	})

	t.Run("unknown plan ID returns 404", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/remediations/nonexistent/approve", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})
}
