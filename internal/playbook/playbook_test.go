// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package playbook

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

var testPlaybookYAML = `
name: handle-retry-storm
description: Automatically handle retry storms by pausing affected queue
version: "1.0"
trigger:
  incident_type: retry_storm
  min_severity: sev3
conditions:
  - field: retry_rate
    operator: gt
    value: "0.25"
actions:
  - type: pause_queue
    parameters:
      reason: "automated retry storm mitigation"
  - type: notify_slack
    parameters:
      channel: "#ops-alerts"
      message: "Retry storm detected, queue paused"
escalation:
  after: "30m"
  channels:
    - pagerduty
  message: "Retry storm not resolved after 30m"
`

func TestParse(t *testing.T) {
	pb, err := Parse([]byte(testPlaybookYAML))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if pb.Name != "handle-retry-storm" {
		t.Errorf("expected 'handle-retry-storm', got %s", pb.Name)
	}
	if len(pb.Actions) != 2 {
		t.Errorf("expected 2 actions, got %d", len(pb.Actions))
	}
	if pb.Escalation == nil {
		t.Error("expected escalation to be set")
	}
}

func TestValidate(t *testing.T) {
	pb, _ := Parse([]byte(testPlaybookYAML))
	if err := pb.Validate(); err != nil {
		t.Errorf("validation should pass: %v", err)
	}

	bad := &Playbook{}
	if err := bad.Validate(); err == nil {
		t.Error("expected validation error for empty playbook")
	}

	invalidAction := &Playbook{
		Name:    "test",
		Trigger: Trigger{IncidentType: "test"},
		Actions: []Action{{Type: "nonexistent_action"}},
	}
	if err := invalidAction.Validate(); err == nil {
		t.Error("expected validation error for invalid action type")
	}
}

func TestMatches(t *testing.T) {
	pb, _ := Parse([]byte(testPlaybookYAML))

	matching := domain.Incident{
		IncType:  domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2,
		QueueIDs: []string{"queue-1"},
	}
	if !pb.Matches(matching) {
		t.Error("expected playbook to match")
	}

	nonMatching := domain.Incident{
		IncType:  domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3,
	}
	if pb.Matches(nonMatching) {
		t.Error("expected playbook NOT to match different incident type")
	}

	lowSeverity := domain.Incident{
		IncType:  domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV5,
	}
	if pb.Matches(lowSeverity) {
		t.Error("expected playbook NOT to match low severity")
	}
}

func TestEngine_RegisterAndEvaluate(t *testing.T) {
	engine := NewEngine(nil)
	pb, _ := Parse([]byte(testPlaybookYAML))

	if err := engine.Register(pb); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	playbooks := engine.List()
	if len(playbooks) != 1 {
		t.Fatalf("expected 1 playbook, got %d", len(playbooks))
	}

	incident := domain.Incident{
		ID:       "inc-1",
		IncType:  domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2,
		QueueIDs: []string{"queue-1"},
	}

	execs, err := engine.Evaluate(context.Background(), incident)
	if err != nil {
		t.Fatalf("evaluate failed: %v", err)
	}
	if len(execs) != 1 {
		t.Fatalf("expected 1 execution, got %d", len(execs))
	}
	if execs[0].Status != "completed" {
		t.Errorf("expected completed, got %s", execs[0].Status)
	}
	if len(execs[0].Steps) != 2 {
		t.Errorf("expected 2 steps, got %d", len(execs[0].Steps))
	}
}

func TestEngine_WaitForApproval(t *testing.T) {
	engine := NewEngine(nil)
	pb := &Playbook{
		Name:    "approval-test",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "wait_for_approval"},
			{Type: "scale_workers"},
		},
	}
	engine.Register(pb)

	incident := domain.Incident{
		ID:       "inc-2",
		IncType:  domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV3,
		QueueIDs: []string{"queue-1"},
	}

	execs, _ := engine.Evaluate(context.Background(), incident)
	if len(execs) != 1 || execs[0].Status != "waiting_approval" {
		t.Errorf("expected waiting_approval status, got %v", execs)
	}
}

func TestEngine_ListExecutions(t *testing.T) {
	engine := NewEngine(nil)
	pb, _ := Parse([]byte(testPlaybookYAML))
	engine.Register(pb)

	engine.Evaluate(context.Background(), domain.Incident{
		ID: "inc-1", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q1"},
	})

	execs := engine.ListExecutions()
	if len(execs) != 1 {
		t.Errorf("expected 1 execution, got %d", len(execs))
	}
}

func TestEngine_ApproveExecution(t *testing.T) {
	engine := NewEngine(nil)
	pb := &Playbook{
		Name:    "approve-test",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "wait_for_approval"},
			{Type: "notify_slack", Parameters: map[string]string{"channel": "#ops"}},
		},
	}
	engine.Register(pb)

	execs, _ := engine.Evaluate(context.Background(), domain.Incident{
		ID: "inc-approve", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q1"},
	})
	if len(execs) == 0 || execs[0].Status != "waiting_approval" {
		t.Fatal("expected waiting_approval")
	}

	approved, err := engine.ApproveExecution(context.Background(), execs[0].ID, "admin@test.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if approved.Status != "completed" {
		t.Errorf("expected completed after approval, got %s", approved.Status)
	}
	if approved.ApprovedBy != "admin@test.com" {
		t.Errorf("expected approver admin@test.com, got %s", approved.ApprovedBy)
	}
	if len(approved.AuditLog) == 0 {
		t.Error("expected audit log entries")
	}
}

func TestEngine_RejectExecution(t *testing.T) {
	engine := NewEngine(nil)
	pb := &Playbook{
		Name:    "reject-test",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "wait_for_approval"},
			{Type: "scale_workers"},
		},
	}
	engine.Register(pb)

	execs, _ := engine.Evaluate(context.Background(), domain.Incident{
		ID: "inc-reject", IncType: domain.IncidentTypeBacklogGrowth,
		Severity: domain.IncidentSeveritySEV2, QueueIDs: []string{"q1"},
	})
	if len(execs) == 0 {
		t.Fatal("expected execution")
	}

	rejected, err := engine.RejectExecution(execs[0].ID, "reviewer@test.com", "not appropriate")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rejected.Status != "failed" {
		t.Errorf("expected failed after rejection, got %s", rejected.Status)
	}
	if len(rejected.AuditLog) == 0 {
		t.Error("expected audit log for rejection")
	}
}

func TestEngine_RollbackExecution(t *testing.T) {
	engine := NewEngine(nil)
	pb := &Playbook{
		Name:    "rollback-test",
		Trigger: Trigger{IncidentType: "retry_storm"},
		Actions: []Action{
			{Type: "pause_queue"},
		},
	}
	engine.Register(pb)

	execs, _ := engine.Evaluate(context.Background(), domain.Incident{
		ID: "inc-rollback", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV1, QueueIDs: []string{"q1"},
	})
	if len(execs) == 0 || execs[0].Status != "completed" {
		t.Fatal("expected completed execution")
	}

	rolled, err := engine.RollbackExecution(context.Background(), execs[0].ID, "ops@test.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rolled.Status != "rolled_back" {
		t.Errorf("expected rolled_back status, got %s", rolled.Status)
	}
	if rolled.RolledBackBy != "ops@test.com" {
		t.Errorf("expected rollback actor ops@test.com, got %s", rolled.RolledBackBy)
	}
	if len(rolled.AuditLog) < 2 {
		t.Errorf("expected at least 2 audit log entries (start + complete), got %d", len(rolled.AuditLog))
	}
}

func TestEngine_ApproveNonWaiting(t *testing.T) {
	engine := NewEngine(nil)
	pb := &Playbook{
		Name:    "no-approval",
		Trigger: Trigger{IncidentType: "retry_storm"},
		Actions: []Action{{Type: "notify_slack"}},
	}
	engine.Register(pb)

	execs, _ := engine.Evaluate(context.Background(), domain.Incident{
		ID: "inc-done", IncType: domain.IncidentTypeRetryStorm,
		Severity: domain.IncidentSeveritySEV1, QueueIDs: []string{"q1"},
	})
	if len(execs) == 0 {
		t.Fatal("expected execution")
	}

	_, err := engine.ApproveExecution(context.Background(), execs[0].ID, "admin")
	if err == nil {
		t.Error("expected error when approving non-waiting execution")
	}
}
