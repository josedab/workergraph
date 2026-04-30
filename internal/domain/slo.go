// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain

import "time"

// SLO defines a Service Level Objective for a queue.
type SLO struct {
	ID          string    `json:"id" yaml:"id"`
	WorkspaceID string    `json:"workspace_id" yaml:"workspace_id"`
	QueueID     string    `json:"queue_id" yaml:"queue_id"`
	Name        string    `json:"name" yaml:"name"`
	Description string    `json:"description" yaml:"description"`
	Metric      string    `json:"metric" yaml:"metric"`
	Target      float64   `json:"target" yaml:"target"`
	Window      string    `json:"window" yaml:"window"`
	CreatedAt   time.Time `json:"created_at" yaml:"-"`
	UpdatedAt   time.Time `json:"updated_at" yaml:"-"`
}

// SLI represents a computed Service Level Indicator value for an SLO.
type SLI struct {
	SLOID       string    `json:"slo_id"`
	Value       float64   `json:"value"`
	Target      float64   `json:"target"`
	Compliant   bool      `json:"compliant"`
	Window      string    `json:"window"`
	MeasuredAt  time.Time `json:"measured_at"`
}

// ErrorBudget represents the remaining error budget for an SLO.
type ErrorBudget struct {
	SLOID           string    `json:"slo_id"`
	TotalBudget     float64   `json:"total_budget"`
	ConsumedBudget  float64   `json:"consumed_budget"`
	RemainingBudget float64   `json:"remaining_budget"`
	BurnRate        float64   `json:"burn_rate"`
	Status          string    `json:"status"`
	MeasuredAt      time.Time `json:"measured_at"`
}

// SLOStatus returns a status string based on remaining budget percentage.
func SLOStatus(remaining, total float64) string {
	if total <= 0 {
		return "unknown"
	}
	ratio := remaining / total
	switch {
	case ratio > 0.5:
		return "green"
	case ratio > 0.2:
		return "yellow"
	default:
		return "red"
	}
}
