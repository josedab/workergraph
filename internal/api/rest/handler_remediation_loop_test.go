// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newLoopTestHandler(t *testing.T) (*rest.Handler, *memory.Store) {
	t.Helper()
	s := memory.NewStore()
	handler := rest.NewHandler(s.Queues(), s.Jobs(), s.Attempts(), s.Workers(), s.WorkerPools(), s.Incidents(), s.Policies(), s.Remediations(), s.Deployments(), s.Owners(), s.Audit(), s.Graph(), adapter.NewRegistry(), nil, nil, nil, nil)
	return handler, s
}

func TestResolutionLoopStatus_DisabledByDefault(t *testing.T) {
	handler, _ := newLoopTestHandler(t)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodGet, "/v1/remediations/loop/status", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Enabled {
		t.Fatal("expected enabled=false when SetResolutionLoop was never called")
	}
}

func TestResolutionLoopApprovals_ListAndApprove(t *testing.T) {
	handler, s := newLoopTestHandler(t)

	engine := remediation.NewEngine(s.Remediations(), s.Audit())
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologySidekiq))

	pb := &playbook.Playbook{
		Name:    "backlog-fix",
		Trigger: playbook.Trigger{IncidentType: "backlog_growth", MinSeverity: "sev5"},
		Actions: []playbook.Action{{Type: "scale_workers", Target: "sidekiq-workers", Parameters: map[string]string{"count": "3"}}},
	}
	cfg := remediation.DefaultLoopConfig()
	cfg.PollInterval = time.Hour // avoid the internal ticker firing during the test
	loop := remediation.NewResolutionLoop(cfg, engine, nil, remediation.StaticPlaybooks([]*playbook.Playbook{pb}), s.Incidents(), s.Queues(), s.Audit())
	handler.SetResolutionLoop(loop, engine)

	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})
	ctx := context.Background()

	incident := domain.Incident{
		ID:          "inc-1",
		WorkspaceID: "ws-1",
		IncType:     domain.IncidentType("backlog_growth"),
		Severity:    domain.IncidentSeveritySEV1, // requires approval under default config
		Status:      domain.IncidentStatusActive,
		QueueIDs:    []string{"q-1"},
		FirstSeenAt: time.Now().UTC(),
	}
	if err := s.UpsertIncident(ctx, incident); err != nil {
		t.Fatalf("seed incident: %v", err)
	}
	loop.HandleIncident(incident)
	loop.ProcessOnce(ctx) // detected -> selecting_playbook
	loop.ProcessOnce(ctx) // selecting_playbook -> awaiting_approval (registers approval request)

	// Status endpoint should now report the feature enabled with one pending approval.
	statusReq := httptest.NewRequest(http.MethodGet, "/v1/remediations/loop/status", nil)
	statusRec := httptest.NewRecorder()
	router.ServeHTTP(statusRec, statusReq)
	var status struct {
		Enabled          bool `json:"enabled"`
		PendingApprovals int  `json:"pending_approvals"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Enabled || status.PendingApprovals != 1 {
		t.Fatalf("status = %+v, want enabled=true pending_approvals=1", status)
	}

	// List pending approvals and extract the plan ID.
	listReq := httptest.NewRequest(http.MethodGet, "/v1/remediations/loop/approvals", nil)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	var listBody struct {
		Data []struct {
			PlanID string `json:"plan_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Data) != 1 {
		t.Fatalf("expected 1 pending approval, got %d", len(listBody.Data))
	}
	planID := listBody.Data[0].PlanID
	if planID == "" {
		t.Fatal("expected non-empty plan_id")
	}

	// Approve it via the REST endpoint.
	approveReq := httptest.NewRequest(http.MethodPost, "/v1/remediations/loop/approvals/"+planID+"/approve", nil)
	approveRec := httptest.NewRecorder()
	router.ServeHTTP(approveRec, approveReq)
	if approveRec.Code != http.StatusOK {
		t.Fatalf("approve status = %d, body = %s", approveRec.Code, approveRec.Body.String())
	}

	if !engine.ApprovalGate().IsApproved(planID) {
		t.Fatal("expected plan to be approved after calling the approve endpoint")
	}
}

func TestApproveRemediationPlan_UnknownPlanReturnsNotFound(t *testing.T) {
	handler, s := newLoopTestHandler(t)
	engine := remediation.NewEngine(s.Remediations(), s.Audit())
	loop := remediation.NewResolutionLoop(remediation.DefaultLoopConfig(), engine, nil, nil, s.Incidents(), s.Queues(), s.Audit())
	handler.SetResolutionLoop(loop, engine)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodPost, "/v1/remediations/loop/approvals/does-not-exist/approve", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
