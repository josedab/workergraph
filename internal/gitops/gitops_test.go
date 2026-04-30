// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package gitops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEngine_LoadAndApply(t *testing.T) {
	dir := t.TempDir()
	policyYAML := `apiVersion: workergraph/v1
kind: Detector
metadata:
  name: high-retry
spec:
  threshold: 0.25
  severity: sev2
`
	if err := os.WriteFile(filepath.Join(dir, "detector.yaml"), []byte(policyYAML), 0644); err != nil {
		t.Fatal(err)
	}

	engine := NewEngine()
	resources, err := engine.LoadDirectory(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1 resource, got %d", len(resources))
	}
	if resources[0].Kind != PolicyKindDetector {
		t.Fatalf("expected Detector, got %s", resources[0].Kind)
	}

	result := engine.Apply(resources, false)
	if result.Created != 1 {
		t.Fatalf("expected 1 created, got %d", result.Created)
	}
}

func TestEngine_DryRun(t *testing.T) {
	engine := NewEngine()
	resources := []PolicyResource{
		{Kind: PolicyKindSLO, Metadata: PolicyMetadata{Name: "latency-p99"}, Spec: map[string]interface{}{"target": 0.999}},
	}

	result := engine.Apply(resources, true)
	if !result.DryRun {
		t.Fatal("expected dry run")
	}
	if result.Created != 1 {
		t.Fatalf("expected 1 would-be-created, got %d", result.Created)
	}

	// Store should be empty after dry run
	stored := engine.GetStore().List()
	if len(stored) != 0 {
		t.Fatal("dry run should not modify store")
	}
}

func TestEngine_Diff(t *testing.T) {
	engine := NewEngine()

	// Apply initial version
	v1 := []PolicyResource{
		{Kind: PolicyKindDetector, Metadata: PolicyMetadata{Name: "retry"}, Spec: map[string]interface{}{"threshold": 0.2}},
	}
	engine.Apply(v1, false)

	// Diff with updated version
	v2 := []PolicyResource{
		{Kind: PolicyKindDetector, Metadata: PolicyMetadata{Name: "retry"}, Spec: map[string]interface{}{"threshold": 0.3}},
	}
	diffs := engine.Diff(v2)
	if len(diffs) != 1 {
		t.Fatalf("expected 1 diff, got %d", len(diffs))
	}
	if diffs[0].Action != "update" {
		t.Fatalf("expected update, got %s", diffs[0].Action)
	}
	if diffs[0].Field != "threshold" {
		t.Fatalf("expected threshold field, got %s", diffs[0].Field)
	}
}

func TestEngine_MultiDocument(t *testing.T) {
	dir := t.TempDir()
	multiYAML := `apiVersion: workergraph/v1
kind: Detector
metadata:
  name: backlog
spec:
  threshold: 100
---
apiVersion: workergraph/v1
kind: SLO
metadata:
  name: availability
spec:
  target: 0.999
`
	if err := os.WriteFile(filepath.Join(dir, "multi.yaml"), []byte(multiYAML), 0644); err != nil {
		t.Fatal(err)
	}

	engine := NewEngine()
	resources, err := engine.LoadDirectory(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2 resources, got %d", len(resources))
	}
}

func TestEngine_InvalidKind(t *testing.T) {
	engine := NewEngine()
	_, err := engine.parseYAML([]byte(`
kind: InvalidKind
metadata:
  name: test
spec: {}
`))
	if err == nil {
		t.Fatal("expected error for invalid kind")
	}
}

func TestEngine_Update(t *testing.T) {
	engine := NewEngine()

	v1 := []PolicyResource{{Kind: PolicyKindPlaybook, Metadata: PolicyMetadata{Name: "restart"}, Spec: map[string]interface{}{"steps": 3}}}
	engine.Apply(v1, false)

	v2 := []PolicyResource{{Kind: PolicyKindPlaybook, Metadata: PolicyMetadata{Name: "restart"}, Spec: map[string]interface{}{"steps": 5}}}
	result := engine.Apply(v2, false)
	if result.Updated != 1 {
		t.Fatalf("expected 1 updated, got %d", result.Updated)
	}
}

func TestPolicyStore_List(t *testing.T) {
	ps := NewPolicyStore()
	ps.Set(PolicyResource{Kind: PolicyKindSLO, Metadata: PolicyMetadata{Name: "b"}})
	ps.Set(PolicyResource{Kind: PolicyKindSLO, Metadata: PolicyMetadata{Name: "a"}})

	list := ps.List()
	if len(list) != 2 {
		t.Fatalf("expected 2, got %d", len(list))
	}
	if list[0].Metadata.Name != "a" {
		t.Fatal("expected sorted order")
	}
}
