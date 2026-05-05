// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package gitops provides Git-based configuration management and policy synchronization.
package gitops

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// PolicyKind identifies the type of a policy resource.
type PolicyKind string

const (
	PolicyKindDetector  PolicyKind = "Detector"
	PolicyKindPlaybook  PolicyKind = "Playbook"
	PolicyKindSLO       PolicyKind = "SLO"
	PolicyKindRouting   PolicyKind = "RoutingRule"
	PolicyKindBaseline  PolicyKind = "Baseline"
)

// PolicyResource is a generic policy definition loaded from YAML.
type PolicyResource struct {
	APIVersion string                 `yaml:"apiVersion" json:"api_version"`
	Kind       PolicyKind             `yaml:"kind" json:"kind"`
	Metadata   PolicyMetadata         `yaml:"metadata" json:"metadata"`
	Spec       map[string]interface{} `yaml:"spec" json:"spec"`
}

// PolicyMetadata holds resource identification.
type PolicyMetadata struct {
	Name        string            `yaml:"name" json:"name"`
	Namespace   string            `yaml:"namespace" json:"namespace"`
	Labels      map[string]string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty" json:"annotations,omitempty"`
}

// DiffEntry represents a change between current and desired state.
type DiffEntry struct {
	ResourceKind PolicyKind `json:"resource_kind"`
	ResourceName string     `json:"resource_name"`
	Action       string     `json:"action"` // "create", "update", "delete"
	Field        string     `json:"field,omitempty"`
	CurrentValue string     `json:"current_value,omitempty"`
	DesiredValue string     `json:"desired_value,omitempty"`
}

// ApplyResult summarizes the outcome of an apply operation.
type ApplyResult struct {
	Applied  int         `json:"applied"`
	Created  int         `json:"created"`
	Updated  int         `json:"updated"`
	Unchanged int        `json:"unchanged"`
	Errors   []string    `json:"errors,omitempty"`
	DryRun   bool        `json:"dry_run"`
	Diffs    []DiffEntry `json:"diffs,omitempty"`
	AppliedAt time.Time  `json:"applied_at"`
}

// PolicyStore holds the current applied policy state.
type PolicyStore struct {
	resources map[string]PolicyResource // key: "Kind/Name"
}

// NewPolicyStore creates an empty policy store.
func NewPolicyStore() *PolicyStore {
	return &PolicyStore{resources: make(map[string]PolicyResource)}
}

func resourceKey(kind PolicyKind, name string) string {
	return fmt.Sprintf("%s/%s", kind, name)
}

// Get returns a policy resource by kind and name.
func (ps *PolicyStore) Get(kind PolicyKind, name string) (PolicyResource, bool) {
	r, ok := ps.resources[resourceKey(kind, name)]
	return r, ok
}

// Set stores a policy resource.
func (ps *PolicyStore) Set(r PolicyResource) {
	ps.resources[resourceKey(r.Kind, r.Metadata.Name)] = r
}

// List returns all stored resources.
func (ps *PolicyStore) List() []PolicyResource {
	result := make([]PolicyResource, 0, len(ps.resources))
	for _, r := range ps.resources {
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool {
		return resourceKey(result[i].Kind, result[i].Metadata.Name) < resourceKey(result[j].Kind, result[j].Metadata.Name)
	})
	return result
}

// Engine handles loading, diffing, and applying policy resources.
type Engine struct {
	store *PolicyStore
}

// NewEngine creates a GitOps policy engine.
func NewEngine() *Engine {
	return &Engine{store: NewPolicyStore()}
}

// LoadFile reads policy resources from a single YAML file.
func (e *Engine) LoadFile(path string) ([]PolicyResource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("gitops: read %s: %w", path, err)
	}
	return e.parseYAML(data)
}

// LoadDirectory reads all YAML files from a directory.
func (e *Engine) LoadDirectory(dir string) ([]PolicyResource, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("gitops: read dir %s: %w", dir, err)
	}

	var resources []PolicyResource
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		loaded, err := e.LoadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		resources = append(resources, loaded...)
	}
	return resources, nil
}

func (e *Engine) parseYAML(data []byte) ([]PolicyResource, error) {
	// Support multi-document YAML
	docs := strings.Split(string(data), "\n---")
	var resources []PolicyResource

	for _, doc := range docs {
		doc = strings.TrimSpace(doc)
		if doc == "" {
			continue
		}
		var r PolicyResource
		if err := yaml.Unmarshal([]byte(doc), &r); err != nil {
			return nil, fmt.Errorf("gitops: parse yaml: %w", err)
		}
		if r.Kind == "" || r.Metadata.Name == "" {
			continue // skip empty/invalid docs
		}
		if err := validateResource(r); err != nil {
			return nil, err
		}
		resources = append(resources, r)
	}
	return resources, nil
}

// Diff computes what would change if the given resources were applied.
func (e *Engine) Diff(desired []PolicyResource) []DiffEntry {
	var diffs []DiffEntry

	for _, d := range desired {
		current, exists := e.store.Get(d.Kind, d.Metadata.Name)
		if !exists {
			diffs = append(diffs, DiffEntry{
				ResourceKind: d.Kind,
				ResourceName: d.Metadata.Name,
				Action:       "create",
			})
			continue
		}
		// Compare specs
		fieldDiffs := compareSpecs(current.Spec, d.Spec)
		for _, fd := range fieldDiffs {
			diffs = append(diffs, DiffEntry{
				ResourceKind: d.Kind,
				ResourceName: d.Metadata.Name,
				Action:       "update",
				Field:        fd.Field,
				CurrentValue: fd.CurrentValue,
				DesiredValue: fd.DesiredValue,
			})
		}
	}

	return diffs
}

// Apply applies the desired resources to the store.
func (e *Engine) Apply(resources []PolicyResource, dryRun bool) *ApplyResult {
	result := &ApplyResult{
		DryRun:    dryRun,
		AppliedAt: time.Now().UTC(),
	}

	diffs := e.Diff(resources)
	result.Diffs = diffs

	if dryRun {
		for _, d := range diffs {
			switch d.Action {
			case "create":
				result.Created++
			case "update":
				result.Updated++
			}
		}
		return result
	}

	for _, r := range resources {
		_, exists := e.store.Get(r.Kind, r.Metadata.Name)
		e.store.Set(r)
		if exists {
			result.Updated++
		} else {
			result.Created++
		}
		result.Applied++
	}

	return result
}

// GetStore returns the policy store for inspection.
func (e *Engine) GetStore() *PolicyStore {
	return e.store
}

// WatchAndSync starts a background loop that reloads from a directory.
func (e *Engine) WatchAndSync(ctx context.Context, dir string, interval time.Duration) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			resources, err := e.LoadDirectory(dir)
			if err != nil {
				slog.Error("gitops: sync failed", "dir", dir, "error", err)
				continue
			}
			if len(resources) == 0 {
				continue
			}
			result := e.Apply(resources, false)
			if result.Created > 0 || result.Updated > 0 {
				slog.Info("gitops: synced policies",
					"created", result.Created,
					"updated", result.Updated,
					"dir", dir,
				)
			}
		}
	}
}

func validateResource(r PolicyResource) error {
	if r.Metadata.Name == "" {
		return fmt.Errorf("gitops: resource metadata.name is required")
	}
	switch r.Kind {
	case PolicyKindDetector, PolicyKindPlaybook, PolicyKindSLO, PolicyKindRouting, PolicyKindBaseline,
		PolicyKindAdapter, PolicyKindAlertRule:
		// valid
	default:
		return fmt.Errorf("gitops: unknown resource kind %q", r.Kind)
	}
	return nil
}

func compareSpecs(current, desired map[string]interface{}) []DiffEntry {
	var diffs []DiffEntry
	for k, dv := range desired {
		cv, ok := current[k]
		if !ok {
			diffs = append(diffs, DiffEntry{
				Field:        k,
				DesiredValue: fmt.Sprintf("%v", dv),
			})
			continue
		}
		if fmt.Sprintf("%v", cv) != fmt.Sprintf("%v", dv) {
			diffs = append(diffs, DiffEntry{
				Field:        k,
				CurrentValue: fmt.Sprintf("%v", cv),
				DesiredValue: fmt.Sprintf("%v", dv),
			})
		}
	}
	return diffs
}
