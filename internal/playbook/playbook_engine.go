// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package playbook

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// Engine manages playbook registration and execution.
type Engine struct {
	mu         sync.RWMutex
	playbooks  []*Playbook
	executions map[string]*Execution
	executor   ActionExecutor
	seqCounter uint64
}

// NewEngine creates a playbook engine.
func NewEngine(executor ActionExecutor) *Engine {
	if executor == nil {
		executor = defaultExecutor
	}
	return &Engine{
		playbooks:  make([]*Playbook, 0),
		executions: make(map[string]*Execution),
		executor:   executor,
	}
}

// Register adds a playbook to the engine.
func (e *Engine) Register(pb *Playbook) error {
	if err := pb.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.playbooks = append(e.playbooks, pb)
	return nil
}

// List returns all registered playbooks.
func (e *Engine) List() []*Playbook {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]*Playbook(nil), e.playbooks...)
}

// Evaluate finds and executes matching playbooks for an incident.
func (e *Engine) Evaluate(ctx context.Context, incident domain.Incident) ([]*Execution, error) {
	e.mu.RLock()
	matching := make([]*Playbook, 0)
	for _, pb := range e.playbooks {
		if pb.Matches(incident) {
			matching = append(matching, pb)
		}
	}
	e.mu.RUnlock()

	var executions []*Execution
	for _, pb := range matching {
		exec, err := e.execute(ctx, pb, incident)
		if err != nil {
			slog.Error("playbook execution failed", "playbook", pb.Name, "incident", incident.ID, "error", err)
			continue
		}
		executions = append(executions, exec)
	}
	return executions, nil
}

func (e *Engine) execute(ctx context.Context, pb *Playbook, incident domain.Incident) (*Execution, error) {
	e.mu.Lock()
	e.seqCounter++
	execID := fmt.Sprintf("exec_%s_%d", pb.Name, e.seqCounter)
	exec := &Execution{
		ID:           execID,
		WorkspaceID:  pb.WorkspaceID,
		PlaybookName: pb.Name,
		IncidentID:   incident.ID,
		Status:       "running",
		Steps:        make([]StepResult, len(pb.Actions)),
		StartedAt:    time.Now().UTC(),
	}
	e.executions[execID] = exec
	e.mu.Unlock()

	for i, action := range pb.Actions {
		exec.Steps[i] = StepResult{
			StepIndex: i,
			Action:    action.Type,
			Status:    "running",
			StartedAt: time.Now().UTC(),
		}

		// Handle wait_for_approval
		if action.Type == "wait_for_approval" {
			exec.Steps[i].Status = "waiting_approval"
			exec.Steps[i].Message = "Waiting for human approval"
			exec.Status = "waiting_approval"
			return exec, nil
		}

		// Resolve target from incident context
		resolvedAction := action
		if resolvedAction.Target == "" && len(incident.QueueIDs) > 0 {
			resolvedAction.Target = incident.QueueIDs[0]
		}

		msg, err := e.executor(ctx, resolvedAction)
		now := time.Now().UTC()
		if err != nil {
			slog.Error("playbook step failed", "step", i, "action", action.Type, "error", err)
			exec.Steps[i].Status = "failed"
			exec.Steps[i].Message = "execution failed"
			exec.Steps[i].EndedAt = now
			exec.Status = "failed"
			exec.CompletedAt = now
			exec.Error = fmt.Sprintf("step %d (%s) failed", i, action.Type)
			return exec, nil
		}

		exec.Steps[i].Status = "completed"
		exec.Steps[i].Message = msg
		exec.Steps[i].EndedAt = now
	}

	exec.Status = "completed"
	exec.CompletedAt = time.Now().UTC()
	return exec, nil
}

// GetExecution retrieves an execution by ID.
func (e *Engine) GetExecution(id string) (*Execution, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	exec, ok := e.executions[id]
	if !ok {
		return nil, fmt.Errorf("execution %q not found", id)
	}
	return exec, nil
}

// ListExecutions returns all executions.
func (e *Engine) ListExecutions() []*Execution {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := make([]*Execution, 0, len(e.executions))
	for _, exec := range e.executions {
		result = append(result, exec)
	}
	return result
}

// ApproveExecution approves a waiting execution and resumes it.
func (e *Engine) ApproveExecution(ctx context.Context, execID, approver string) (*Execution, error) {
	e.mu.Lock()
	exec, ok := e.executions[execID]
	if !ok {
		e.mu.Unlock()
		return nil, fmt.Errorf("execution %q not found", execID)
	}
	if exec.Status != "waiting_approval" {
		e.mu.Unlock()
		return nil, fmt.Errorf("execution %q is not waiting for approval (status: %s)", execID, exec.Status)
	}
	exec.ApprovedBy = approver
	exec.ApprovedAt = time.Now().UTC()
	exec.AuditLog = append(exec.AuditLog, AuditEntry{
		Timestamp: time.Now().UTC(),
		Actor:     approver,
		Action:    "approve",
		Details:   fmt.Sprintf("Execution approved by %s", approver),
	})
	e.mu.Unlock()

	return e.resumeExecution(ctx, exec)
}

// RejectExecution rejects a waiting execution.
func (e *Engine) RejectExecution(execID, rejector, reason string) (*Execution, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	exec, ok := e.executions[execID]
	if !ok {
		return nil, fmt.Errorf("execution %q not found", execID)
	}
	if exec.Status != "waiting_approval" {
		return nil, fmt.Errorf("execution %q is not waiting for approval", execID)
	}
	now := time.Now().UTC()
	exec.Status = "failed"
	exec.CompletedAt = now
	exec.Error = fmt.Sprintf("rejected by %s: %s", rejector, reason)
	exec.AuditLog = append(exec.AuditLog, AuditEntry{
		Timestamp: now,
		Actor:     rejector,
		Action:    "reject",
		Details:   reason,
	})
	return exec, nil
}

// RollbackExecution rolls back a completed or failed execution by executing
// rollback actions in reverse order.
func (e *Engine) RollbackExecution(ctx context.Context, execID, actor string) (*Execution, error) {
	e.mu.Lock()
	exec, ok := e.executions[execID]
	if !ok {
		e.mu.Unlock()
		return nil, fmt.Errorf("execution %q not found", execID)
	}
	if exec.Status != "completed" && exec.Status != "failed" {
		e.mu.Unlock()
		return nil, fmt.Errorf("execution %q cannot be rolled back (status: %s)", execID, exec.Status)
	}
	exec.AuditLog = append(exec.AuditLog, AuditEntry{
		Timestamp: time.Now().UTC(),
		Actor:     actor,
		Action:    "rollback_start",
		Details:   "Rollback initiated",
	})
	e.mu.Unlock()

	// Rollback completed steps in reverse order
	for i := len(exec.Steps) - 1; i >= 0; i-- {
		step := &exec.Steps[i]
		if step.Status != "completed" {
			continue
		}
		rollbackAction := rollbackActionFor(step.Action)
		if rollbackAction == "" {
			step.RollbackInfo = "no rollback action available"
			continue
		}
		msg, err := e.executor(ctx, Action{Type: rollbackAction, Target: step.Message})
		if err != nil {
			step.RollbackInfo = fmt.Sprintf("rollback failed: %v", err)
			slog.Error("playbook rollback step failed", "execution", execID, "step", i, "error", err)
		} else {
			step.Status = "rolled_back"
			step.RollbackInfo = msg
		}
	}

	now := time.Now().UTC()
	exec.Status = "rolled_back"
	exec.RolledBackAt = now
	exec.RolledBackBy = actor
	exec.AuditLog = append(exec.AuditLog, AuditEntry{
		Timestamp: now,
		Actor:     actor,
		Action:    "rollback_complete",
		Details:   "Rollback completed",
	})

	return exec, nil
}

func (e *Engine) resumeExecution(ctx context.Context, exec *Execution) (*Execution, error) {
	// Find the playbook to get remaining actions
	e.mu.RLock()
	var pb *Playbook
	for _, p := range e.playbooks {
		if p.Name == exec.PlaybookName {
			pb = p
			break
		}
	}
	e.mu.RUnlock()

	if pb == nil {
		exec.Status = "failed"
		exec.Error = "playbook not found for resume"
		return exec, nil
	}

	// Find the approval step and continue from the next step
	startIdx := -1
	for i, step := range exec.Steps {
		if step.Status == "waiting_approval" {
			exec.Steps[i].Status = "completed"
			exec.Steps[i].Message = fmt.Sprintf("Approved by %s", exec.ApprovedBy)
			exec.Steps[i].EndedAt = time.Now().UTC()
			startIdx = i + 1
			break
		}
	}

	if startIdx < 0 || startIdx >= len(pb.Actions) {
		exec.Status = "completed"
		exec.CompletedAt = time.Now().UTC()
		return exec, nil
	}

	exec.Status = "running"

	for i := startIdx; i < len(pb.Actions); i++ {
		action := pb.Actions[i]
		exec.Steps[i] = StepResult{
			StepIndex: i,
			Action:    action.Type,
			Status:    "running",
			StartedAt: time.Now().UTC(),
		}

		if action.Type == "wait_for_approval" {
			exec.Steps[i].Status = "waiting_approval"
			exec.Steps[i].Message = "Waiting for human approval"
			exec.Status = "waiting_approval"
			return exec, nil
		}

		msg, err := e.executor(ctx, action)
		now := time.Now().UTC()
		if err != nil {
			exec.Steps[i].Status = "failed"
			exec.Steps[i].Message = err.Error()
			exec.Steps[i].EndedAt = now
			exec.Status = "failed"
			exec.CompletedAt = now
			exec.Error = fmt.Sprintf("step %d (%s) failed: %v", i, action.Type, err)
			return exec, nil
		}
		exec.Steps[i].Status = "completed"
		exec.Steps[i].Message = msg
		exec.Steps[i].EndedAt = now
	}

	exec.Status = "completed"
	exec.CompletedAt = time.Now().UTC()
	return exec, nil
}

// rollbackActionFor returns the reverse action for a given action type.
func rollbackActionFor(actionType string) string {
	reverseActions := map[string]string{
		"pause_queue":     "resume_queue",
		"resume_queue":    "pause_queue",
		"scale_workers":   "scale_workers",
		"restart_workers": "",
	}
	return reverseActions[actionType]
}

func defaultExecutor(_ context.Context, action Action) (string, error) {
	return fmt.Sprintf("%s on %s executed successfully", action.Type, action.Target), nil
}
