// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package gitops

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Extended resource kinds for declarative configuration.
const (
	PolicyKindAdapter   PolicyKind = "Adapter"
	PolicyKindAlertRule PolicyKind = "AlertRule"
)

// DriftResult represents the outcome of a drift detection comparison.
type DriftResult struct {
	CheckedAt    time.Time   `json:"checked_at"`
	DriftEntries []DiffEntry `json:"drift_entries"`
	InSync       bool        `json:"in_sync"`
	ResourceCount int        `json:"resource_count"`
}

// DriftDetector periodically compares declared config against runtime state.
type DriftDetector struct {
	mu         sync.RWMutex
	engine     *Engine
	configDir  string
	interval   time.Duration
	lastResult *DriftResult
}

// NewDriftDetector creates a drift detector.
func NewDriftDetector(engine *Engine, configDir string, interval time.Duration) *DriftDetector {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	return &DriftDetector{
		engine:    engine,
		configDir: configDir,
		interval:  interval,
	}
}

// Check performs a one-time drift detection check.
func (dd *DriftDetector) Check() (*DriftResult, error) {
	resources, err := dd.engine.LoadDirectory(dd.configDir)
	if err != nil {
		return nil, fmt.Errorf("drift: load directory: %w", err)
	}

	diffs := dd.engine.Diff(resources)
	result := &DriftResult{
		CheckedAt:     time.Now().UTC(),
		DriftEntries:  diffs,
		InSync:        len(diffs) == 0,
		ResourceCount: len(resources),
	}

	dd.mu.Lock()
	dd.lastResult = result
	dd.mu.Unlock()

	return result, nil
}

// LastResult returns the most recent drift check result.
func (dd *DriftDetector) LastResult() *DriftResult {
	dd.mu.RLock()
	defer dd.mu.RUnlock()
	return dd.lastResult
}

// Run starts periodic drift detection.
func (dd *DriftDetector) Run(ctx context.Context) {
	ticker := time.NewTicker(dd.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			result, err := dd.Check()
			if err != nil {
				slog.Error("drift: check failed", "error", err)
				continue
			}
			if !result.InSync {
				slog.Warn("drift: configuration drift detected",
					"drifted", len(result.DriftEntries),
					"resources", result.ResourceCount,
				)
			}
		}
	}
}

// PlanResult represents the outcome of a plan (dry-run) operation.
type PlanResult struct {
	DryRun    bool        `json:"dry_run"`
	Changes   []DiffEntry `json:"changes"`
	Creates   int         `json:"creates"`
	Updates   int         `json:"updates"`
	NoChange  int         `json:"no_change"`
	PlanTime  time.Time   `json:"plan_time"`
}

// Plan performs a dry-run of applying resources from a directory.
func (e *Engine) Plan(dir string) (*PlanResult, error) {
	resources, err := e.LoadDirectory(dir)
	if err != nil {
		return nil, fmt.Errorf("plan: load directory: %w", err)
	}

	diffs := e.Diff(resources)
	result := &PlanResult{
		DryRun:   true,
		Changes:  diffs,
		PlanTime: time.Now().UTC(),
	}

	for _, d := range diffs {
		switch d.Action {
		case "create":
			result.Creates++
		case "update":
			result.Updates++
		}
	}
	result.NoChange = len(resources) - result.Creates - result.Updates
	if result.NoChange < 0 {
		result.NoChange = 0
	}

	return result, nil
}

// SchemaDefinition describes a resource kind's JSON schema.
type SchemaDefinition struct {
	Kind        PolicyKind             `json:"kind"`
	Version     string                 `json:"version"`
	Description string                 `json:"description"`
	Properties  map[string]SchemaField `json:"properties"`
	Required    []string               `json:"required"`
}

// SchemaField describes a single field in a resource schema.
type SchemaField struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Default     string `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

// GetSchemas returns JSON Schema definitions for all resource kinds.
func GetSchemas() []SchemaDefinition {
	return []SchemaDefinition{
		{
			Kind: PolicyKindDetector, Version: "workergraph.io/v1",
			Description: "Anomaly detector configuration",
			Properties: map[string]SchemaField{
				"type":           {Type: "string", Description: "Detector type", Enum: []string{"backlog", "retry_storm", "stalled", "heartbeat", "dead_letter"}},
				"threshold":      {Type: "number", Description: "Detection threshold"},
				"window_seconds": {Type: "integer", Description: "Detection window in seconds"},
				"enabled":        {Type: "boolean", Description: "Whether detector is enabled", Default: "true"},
			},
			Required: []string{"type"},
		},
		{
			Kind: PolicyKindPlaybook, Version: "workergraph.io/v1",
			Description: "Remediation playbook definition",
			Properties: map[string]SchemaField{
				"trigger":       {Type: "string", Description: "Incident type that triggers this playbook"},
				"severity_min":  {Type: "string", Description: "Minimum severity to trigger"},
				"actions":       {Type: "array", Description: "List of remediation actions"},
				"approval_mode": {Type: "string", Description: "Approval mode", Enum: []string{"auto", "manual", "admin"}},
			},
			Required: []string{"trigger", "actions"},
		},
		{
			Kind: PolicyKindSLO, Version: "workergraph.io/v1",
			Description: "Service Level Objective definition",
			Properties: map[string]SchemaField{
				"target":        {Type: "number", Description: "SLO target (0-1)"},
				"window":        {Type: "string", Description: "Evaluation window (e.g., 7d, 30d)"},
				"metric":        {Type: "string", Description: "Metric to track", Enum: []string{"latency_p99", "success_rate", "throughput"}},
				"queue_pattern": {Type: "string", Description: "Queue pattern to match"},
			},
			Required: []string{"target", "metric"},
		},
		{
			Kind: PolicyKindRouting, Version: "workergraph.io/v1",
			Description: "Alert routing rule",
			Properties: map[string]SchemaField{
				"severity":    {Type: "string", Description: "Severity filter"},
				"team":        {Type: "string", Description: "Target team"},
				"channel":     {Type: "string", Description: "Notification channel (slack, pagerduty, opsgenie)"},
				"channel_id":  {Type: "string", Description: "Channel/service ID"},
			},
			Required: []string{"team", "channel"},
		},
		{
			Kind: PolicyKindAdapter, Version: "workergraph.io/v1",
			Description: "Queue adapter configuration",
			Properties: map[string]SchemaField{
				"type":          {Type: "string", Description: "Adapter type", Enum: []string{"sidekiq", "celery", "bullmq", "kafka", "sqs", "temporal"}},
				"enabled":       {Type: "boolean", Description: "Whether adapter is enabled", Default: "true"},
				"poll_interval": {Type: "string", Description: "Polling interval (e.g., 10s)"},
				"redis_addr":    {Type: "string", Description: "Redis address (for Redis-based adapters)"},
				"broker_url":    {Type: "string", Description: "Broker URL (for Celery)"},
			},
			Required: []string{"type"},
		},
		{
			Kind: PolicyKindAlertRule, Version: "workergraph.io/v1",
			Description: "Alert rule definition",
			Properties: map[string]SchemaField{
				"condition":     {Type: "string", Description: "Alert condition expression"},
				"severity":      {Type: "string", Description: "Alert severity", Enum: []string{"sev1", "sev2", "sev3", "sev4", "sev5"}},
				"for":           {Type: "string", Description: "Duration condition must be true (e.g., 5m)"},
				"annotations":   {Type: "object", Description: "Alert annotations"},
				"labels":        {Type: "object", Description: "Alert labels"},
			},
			Required: []string{"condition", "severity"},
		},
	}
}

// ExportState exports the current policy store as YAML-compatible JSON.
func (e *Engine) ExportState() ([]byte, error) {
	resources := e.store.List()
	return json.MarshalIndent(resources, "", "  ")
}

// ValidateExtended validates a resource with extended kind support.
func ValidateExtended(r PolicyResource) error {
	if r.Metadata.Name == "" {
		return fmt.Errorf("gitops: resource metadata.name is required")
	}
	switch r.Kind {
	case PolicyKindDetector, PolicyKindPlaybook, PolicyKindSLO, PolicyKindRouting, PolicyKindBaseline, PolicyKindAdapter, PolicyKindAlertRule:
		// valid
	default:
		return fmt.Errorf("gitops: unknown resource kind %q", r.Kind)
	}
	return nil
}

// BulkApply applies resources from multiple directories.
func (e *Engine) BulkApply(dirs []string, dryRun bool) (*ApplyResult, error) {
	var allResources []PolicyResource
	for _, dir := range dirs {
		resources, err := e.LoadDirectory(dir)
		if err != nil {
			return nil, fmt.Errorf("bulk apply: %w", err)
		}
		allResources = append(allResources, resources...)
	}

	sort.Slice(allResources, func(i, j int) bool {
		return resourceKey(allResources[i].Kind, allResources[i].Metadata.Name) <
			resourceKey(allResources[j].Kind, allResources[j].Metadata.Name)
	})

	return e.Apply(allResources, dryRun), nil
}
