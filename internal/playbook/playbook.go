// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package playbook implements automated runbook execution and approval workflows.
package playbook

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/workergraph/workergraph/internal/domain"
)

// Playbook defines an automated response to incidents.
type Playbook struct {
	Name        string      `yaml:"name" json:"name"`
	Description string      `yaml:"description" json:"description"`
	Version     string      `yaml:"version" json:"version"`
	WorkspaceID string      `yaml:"-" json:"workspace_id,omitempty"`
	Trigger     Trigger     `yaml:"trigger" json:"trigger"`
	Conditions  []Condition `yaml:"conditions" json:"conditions"`
	Actions     []Action    `yaml:"actions" json:"actions"`
	Escalation  *Escalation `yaml:"escalation,omitempty" json:"escalation,omitempty"`
}

// Trigger defines when a playbook should be evaluated.
type Trigger struct {
	IncidentType string `yaml:"incident_type" json:"incident_type"`
	MinSeverity  string `yaml:"min_severity" json:"min_severity"`
	QueuePattern string `yaml:"queue_pattern,omitempty" json:"queue_pattern,omitempty"`
}

// Condition defines a prerequisite that must be met before actions execute.
type Condition struct {
	Field    string `yaml:"field" json:"field"`
	Operator string `yaml:"operator" json:"operator"`
	Value    string `yaml:"value" json:"value"`
}

// Action defines a single step in the playbook.
type Action struct {
	Type       string            `yaml:"type" json:"type"`
	Target     string            `yaml:"target,omitempty" json:"target,omitempty"`
	Parameters map[string]string `yaml:"parameters,omitempty" json:"parameters,omitempty"`
	WaitFor    string            `yaml:"wait_for,omitempty" json:"wait_for,omitempty"`
}

// Escalation defines what happens if the playbook cannot resolve the incident.
type Escalation struct {
	After    string   `yaml:"after" json:"after"`
	Channels []string `yaml:"channels" json:"channels"`
	Message  string   `yaml:"message" json:"message"`
}

// Execution tracks the runtime state of a playbook execution.
type Execution struct {
	ID           string         `json:"id"`
	WorkspaceID  string         `json:"workspace_id,omitempty"`
	PlaybookName string         `json:"playbook_name"`
	IncidentID   string         `json:"incident_id"`
	Status       string         `json:"status"` // running, completed, failed, waiting_approval, rolled_back
	Steps        []StepResult   `json:"steps"`
	StartedAt    time.Time      `json:"started_at"`
	CompletedAt  time.Time      `json:"completed_at,omitempty"`
	Error        string         `json:"error,omitempty"`
	ApprovedBy   string         `json:"approved_by,omitempty"`
	ApprovedAt   time.Time      `json:"approved_at,omitempty"`
	RolledBackAt time.Time      `json:"rolled_back_at,omitempty"`
	RolledBackBy string         `json:"rolled_back_by,omitempty"`
	AuditLog     []AuditEntry   `json:"audit_log"`
}

// StepResult tracks the outcome of a single action step.
type StepResult struct {
	StepIndex    int       `json:"step_index"`
	Action       string    `json:"action"`
	Status       string    `json:"status"` // pending, running, completed, failed, waiting_approval, rolled_back
	Message      string    `json:"message"`
	StartedAt    time.Time `json:"started_at"`
	EndedAt      time.Time `json:"ended_at,omitempty"`
	RollbackInfo string    `json:"rollback_info,omitempty"`
}

// AuditEntry records an action taken on an execution for audit trail.
type AuditEntry struct {
	Timestamp time.Time `json:"timestamp"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
}

// ValidActionTypes lists the supported action types.
var ValidActionTypes = map[string]bool{
	"pause_queue":         true,
	"resume_queue":        true,
	"scale_workers":       true,
	"restart_workers":     true,
	"notify_slack":        true,
	"notify_pagerduty":    true,
	"wait_for_approval":   true,
	"run_diagnostic":      true,
	"create_incident":     true,
	"resolve_incident":    true,
}

// Parse parses a YAML playbook definition.
func Parse(data []byte) (*Playbook, error) {
	var pb Playbook
	if err := yaml.Unmarshal(data, &pb); err != nil {
		return nil, fmt.Errorf("playbook: parse failed: %w", err)
	}
	return &pb, nil
}

// Validate checks that a playbook is well-formed.
func (p *Playbook) Validate() error {
	var errs []string
	if p.Name == "" {
		errs = append(errs, "name is required")
	}
	if p.Trigger.IncidentType == "" {
		errs = append(errs, "trigger.incident_type is required")
	}
	if len(p.Actions) == 0 {
		errs = append(errs, "at least one action is required")
	}
	for i, action := range p.Actions {
		if !ValidActionTypes[action.Type] {
			errs = append(errs, fmt.Sprintf("action[%d]: unknown type %q", i, action.Type))
		}
	}
	for i, cond := range p.Conditions {
		if cond.Field == "" || cond.Operator == "" {
			errs = append(errs, fmt.Sprintf("condition[%d]: field and operator are required", i))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("playbook validation failed: %s", strings.Join(errs, "; "))
	}
	return nil
}

// Matches checks if a playbook should trigger for the given incident.
func (p *Playbook) Matches(incident domain.Incident) bool {
	if p.Trigger.IncidentType != "" && string(incident.IncType) != p.Trigger.IncidentType {
		return false
	}
	if p.Trigger.MinSeverity != "" {
		if !severityAtLeast(incident.Severity, domain.IncidentSeverity(p.Trigger.MinSeverity)) {
			return false
		}
	}
	if p.Trigger.QueuePattern != "" && len(incident.QueueIDs) > 0 {
		matched := false
		for _, qid := range incident.QueueIDs {
			if strings.Contains(qid, p.Trigger.QueuePattern) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func severityAtLeast(actual, minimum domain.IncidentSeverity) bool {
	order := map[domain.IncidentSeverity]int{
		domain.IncidentSeveritySEV1: 1,
		domain.IncidentSeveritySEV2: 2,
		domain.IncidentSeveritySEV3: 3,
		domain.IncidentSeveritySEV4: 4,
		domain.IncidentSeveritySEV5: 5,
	}
	return order[actual] <= order[minimum]
}

// ActionExecutor executes playbook actions.
type ActionExecutor func(ctx context.Context, action Action) (string, error)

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
