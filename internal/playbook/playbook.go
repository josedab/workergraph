// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package playbook implements automated runbook execution and approval workflows.
package playbook

import (
	"context"
	"fmt"
	"strings"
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
