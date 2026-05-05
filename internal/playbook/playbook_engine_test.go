// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package playbook

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

// --- Engine tests focusing on execution pipeline ---

func TestEngine_Register_InvalidPlaybook(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	err := eng.Register(&Playbook{}) // missing Name
	if err == nil {
		t.Error("expected error for invalid playbook")
	}
}

func TestEngine_Register_AndList(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	pb := &Playbook{
		Name:    "test-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{{Type: "pause_queue", Target: "q1"}},
	}
	if err := eng.Register(pb); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	list := eng.List()
	if len(list) != 1 || list[0].Name != "test-pb" {
		t.Errorf("expected 1 playbook named test-pb, got %d", len(list))
	}
}

func TestEngine_Evaluate_MatchingPlaybook(t *testing.T) {
	t.Parallel()
	var executed []string
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		executed = append(executed, action.Type)
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "growth-handler",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "pause_queue", Target: "q1"},
			{Type: "scale_workers", Target: "pool-1"},
		},
	})

	incident := domain.Incident{
		ID:      "inc-1",
		IncType: "backlog_growth",
	}

	execs, err := eng.Evaluate(context.Background(), incident)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(execs) != 1 {
		t.Fatalf("expected 1 execution, got %d", len(execs))
	}
	if execs[0].Status != "completed" {
		t.Errorf("expected completed, got %q", execs[0].Status)
	}
	if len(executed) != 2 {
		t.Errorf("expected 2 actions executed, got %d", len(executed))
	}
}

func TestEngine_Evaluate_NoMatch(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	eng.Register(&Playbook{
		Name:    "growth-handler",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{{Type: "pause_queue"}},
	})

	incident := domain.Incident{ID: "inc-1", IncType: "retry_storm"}
	execs, err := eng.Evaluate(context.Background(), incident)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(execs) != 0 {
		t.Errorf("expected 0 executions for non-matching incident, got %d", len(execs))
	}
}

func TestEngine_Execute_ActionFailure_StopsExecution(t *testing.T) {
	t.Parallel()
	callCount := 0
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		callCount++
		if action.Type == "scale_workers" {
			return "", fmt.Errorf("scale failed")
		}
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "fail-handler",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "pause_queue", Target: "q1"},
			{Type: "scale_workers", Target: "pool-1"},
			{Type: "resume_queue", Target: "q1"},
		},
	})

	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})
	if len(execs) != 1 {
		t.Fatalf("expected 1 execution, got %d", len(execs))
	}

	exec := execs[0]
	if exec.Status != "failed" {
		t.Errorf("expected failed status, got %q", exec.Status)
	}
	if exec.Error == "" {
		t.Error("expected non-empty error message")
	}
	// Should have run 2 actions (pause succeeded, scale failed, resume not reached)
	if callCount != 2 {
		t.Errorf("expected 2 action calls, got %d", callCount)
	}
	if exec.Steps[0].Status != "completed" {
		t.Errorf("step 0 should be completed, got %q", exec.Steps[0].Status)
	}
	if exec.Steps[1].Status != "failed" {
		t.Errorf("step 1 should be failed, got %q", exec.Steps[1].Status)
	}
}

func TestEngine_ApproveExecution_AuditTrail(t *testing.T) {
	t.Parallel()
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		return "executed", nil
	})

	eng.Register(&Playbook{
		Name:    "approval-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "pause_queue", Target: "q1"},
			{Type: "wait_for_approval"},
			{Type: "scale_workers", Target: "pool-1"},
		},
	})

	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})
	if len(execs) != 1 || execs[0].Status != "waiting_approval" {
		t.Fatalf("expected waiting_approval, got %q", execs[0].Status)
	}

	execID := execs[0].ID
	result, err := eng.ApproveExecution(context.Background(), execID, "admin@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "completed" {
		t.Errorf("expected completed after approval, got %q", result.Status)
	}
	if result.ApprovedBy != "admin@example.com" {
		t.Errorf("expected approver admin@example.com, got %q", result.ApprovedBy)
	}
	if result.ApprovedAt.IsZero() {
		t.Error("expected non-zero ApprovedAt")
	}
	if len(result.AuditLog) != 1 {
		t.Errorf("expected 1 audit entry, got %d", len(result.AuditLog))
	}
	if result.AuditLog[0].Action != "approve" {
		t.Errorf("expected audit action approve, got %q", result.AuditLog[0].Action)
	}
}

func TestEngine_RejectExecution_AuditTrail(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	eng.Register(&Playbook{
		Name:    "reject-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "wait_for_approval"},
			{Type: "scale_workers"},
		},
	})

	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})
	execID := execs[0].ID

	result, err := eng.RejectExecution(execID, "security@example.com", "too risky")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "failed" {
		t.Errorf("expected failed after rejection, got %q", result.Status)
	}
	if len(result.AuditLog) != 1 || result.AuditLog[0].Action != "reject" {
		t.Error("expected reject audit entry")
	}
}

func TestEngine_RejectExecution_NotFound(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	_, err := eng.RejectExecution("nonexistent", "user", "reason")
	if err == nil {
		t.Error("expected error for nonexistent execution")
	}
}

func TestEngine_RejectExecution_NotWaiting(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	eng.Register(&Playbook{
		Name:    "immediate-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{{Type: "pause_queue"}},
	})
	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})

	_, err := eng.RejectExecution(execs[0].ID, "user", "reason")
	if err == nil {
		t.Error("expected error for non-waiting execution")
	}
}

func TestEngine_RollbackExecution_ReverseOrder(t *testing.T) {
	t.Parallel()
	var rollbackOrder []string
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		rollbackOrder = append(rollbackOrder, action.Type)
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "rollback-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "pause_queue", Target: "q1"},
			{Type: "scale_workers", Target: "pool-1"},
		},
	})

	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})
	execID := execs[0].ID
	rollbackOrder = nil // reset after execute

	result, err := eng.RollbackExecution(context.Background(), execID, "ops@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "rolled_back" {
		t.Errorf("expected rolled_back, got %q", result.Status)
	}
	if result.RolledBackBy != "ops@example.com" {
		t.Errorf("expected ops@example.com, got %q", result.RolledBackBy)
	}
	// Rollback should execute in reverse: scale_workers first, then resume_queue
	if len(rollbackOrder) != 2 {
		t.Errorf("expected 2 rollback actions, got %d", len(rollbackOrder))
	}
	if len(rollbackOrder) >= 2 && rollbackOrder[0] != "scale_workers" {
		t.Errorf("expected scale_workers rollback first, got %q", rollbackOrder[0])
	}
	// Audit log should have rollback_start and rollback_complete
	if len(result.AuditLog) < 2 {
		t.Errorf("expected at least 2 audit entries, got %d", len(result.AuditLog))
	}
}

func TestEngine_RollbackExecution_PartialCompletion(t *testing.T) {
	t.Parallel()
	callCount := 0
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		callCount++
		if callCount == 2 {
			return "", fmt.Errorf("step failed")
		}
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "partial-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "pause_queue", Target: "q1"},
			{Type: "scale_workers", Target: "pool-1"},
			{Type: "restart_workers", Target: "pool-1"},
		},
	})

	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})
	execID := execs[0].ID

	result, err := eng.RollbackExecution(context.Background(), execID, "ops")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "rolled_back" {
		t.Errorf("expected rolled_back, got %q", result.Status)
	}
	// Only the completed step (pause_queue) should be rolled back
	rolledBackCount := 0
	for _, step := range result.Steps {
		if step.Status == "rolled_back" {
			rolledBackCount++
		}
	}
	if rolledBackCount != 1 {
		t.Errorf("expected 1 rolled back step, got %d", rolledBackCount)
	}
}

func TestEngine_RollbackExecution_NotFound(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	_, err := eng.RollbackExecution(context.Background(), "nonexistent", "user")
	if err == nil {
		t.Error("expected error for nonexistent execution")
	}
}

func TestEngine_RollbackExecution_InvalidStatus(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	eng.Register(&Playbook{
		Name:    "wait-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{{Type: "wait_for_approval"}},
	})
	execs, _ := eng.Evaluate(context.Background(), domain.Incident{ID: "inc-1", IncType: "backlog_growth"})

	_, err := eng.RollbackExecution(context.Background(), execs[0].ID, "user")
	if err == nil {
		t.Error("expected error for rollback of waiting_approval execution")
	}
}

func TestRollbackActionFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected string
	}{
		{"pause_queue", "resume_queue"},
		{"resume_queue", "pause_queue"},
		{"scale_workers", "scale_workers"},
		{"restart_workers", ""},
		{"unknown_action", ""},
	}
	for _, tt := range tests {
		if got := rollbackActionFor(tt.input); got != tt.expected {
			t.Errorf("rollbackActionFor(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestDefaultExecutor(t *testing.T) {
	t.Parallel()
	msg, err := defaultExecutor(context.Background(), Action{Type: "pause_queue", Target: "q1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg == "" {
		t.Error("expected non-empty message")
	}
}

func TestDefaultExecutor_UnknownType(t *testing.T) {
	t.Parallel()
	msg, err := defaultExecutor(context.Background(), Action{Type: "magic_trick", Target: "hat"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg == "" {
		t.Error("expected non-empty message even for unknown type")
	}
}

func TestEngine_ConcurrentEvaluateAndApprove(t *testing.T) {
	t.Parallel()
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "concurrent-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{
			{Type: "wait_for_approval"},
			{Type: "pause_queue"},
		},
	})

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			execs, _ := eng.Evaluate(context.Background(), domain.Incident{
				ID:      fmt.Sprintf("inc-%d", n),
				IncType: "backlog_growth",
			})
			for _, exec := range execs {
				eng.ApproveExecution(context.Background(), exec.ID, "user")
			}
		}(i)
	}
	wg.Wait()

	// Verify no data corruption
	allExecs := eng.ListExecutions()
	if len(allExecs) != 20 {
		t.Errorf("expected 20 executions, got %d", len(allExecs))
	}
}

func TestEngine_Execute_ResolvesTargetFromIncident(t *testing.T) {
	t.Parallel()
	var capturedTarget string
	eng := NewEngine(func(_ context.Context, action Action) (string, error) {
		capturedTarget = action.Target
		return "ok", nil
	})

	eng.Register(&Playbook{
		Name:    "resolve-pb",
		Version: "1.0",
		Trigger: Trigger{IncidentType: "backlog_growth"},
		Actions: []Action{{Type: "pause_queue"}}, // no explicit target
	})

	eng.Evaluate(context.Background(), domain.Incident{
		ID:       "inc-1",
		IncType:  "backlog_growth",
		QueueIDs: []string{"q-resolved"},
	})

	if capturedTarget != "q-resolved" {
		t.Errorf("expected target q-resolved from incident, got %q", capturedTarget)
	}
}

func TestEngine_GetExecution_NotFound(t *testing.T) {
	t.Parallel()
	eng := NewEngine(nil)
	_, err := eng.GetExecution("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent execution")
	}
}
