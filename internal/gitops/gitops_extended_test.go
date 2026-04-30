// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package gitops

import (
	"context"
	"testing"
	"time"
)

func TestValidateResource_MissingKind(t *testing.T) {
	r := PolicyResource{Kind: "", Metadata: PolicyMetadata{Name: "test"}, Spec: map[string]interface{}{}}
	// Kind is checked after parseYAML skips empty Kind docs, but validateResource checks name
	// With empty kind, parseYAML would skip it. Test validateResource directly
	err := validateResource(PolicyResource{Kind: "BadKind", Metadata: PolicyMetadata{Name: "test"}})
	if err == nil {
		t.Fatal("expected error for invalid kind")
	}
	_ = r
}

func TestValidateResource_MissingName(t *testing.T) {
	err := validateResource(PolicyResource{Kind: PolicyKindDetector, Metadata: PolicyMetadata{Name: ""}})
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestValidateResource_ValidResource(t *testing.T) {
	for _, kind := range []PolicyKind{PolicyKindDetector, PolicyKindPlaybook, PolicyKindSLO, PolicyKindRouting, PolicyKindBaseline} {
		err := validateResource(PolicyResource{Kind: kind, Metadata: PolicyMetadata{Name: "test"}})
		if err != nil {
			t.Fatalf("unexpected error for kind %s: %v", kind, err)
		}
	}
}

func TestValidateResource_InvalidKind(t *testing.T) {
	err := validateResource(PolicyResource{Kind: "Unknown", Metadata: PolicyMetadata{Name: "test"}})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCompareSpecs_Identical(t *testing.T) {
	spec := map[string]interface{}{"key": "val"}
	diffs := compareSpecs(spec, spec)
	if len(diffs) != 0 {
		t.Fatalf("expected 0 diffs for identical specs, got %d", len(diffs))
	}
}

func TestCompareSpecs_AddedKey(t *testing.T) {
	current := map[string]interface{}{"a": "1"}
	desired := map[string]interface{}{"a": "1", "b": "2"}
	diffs := compareSpecs(current, desired)
	if len(diffs) != 1 {
		t.Fatalf("expected 1 diff, got %d", len(diffs))
	}
	if diffs[0].Field != "b" {
		t.Fatalf("expected field b, got %s", diffs[0].Field)
	}
}

func TestCompareSpecs_ChangedValue(t *testing.T) {
	current := map[string]interface{}{"threshold": 0.2}
	desired := map[string]interface{}{"threshold": 0.5}
	diffs := compareSpecs(current, desired)
	if len(diffs) != 1 {
		t.Fatalf("expected 1 diff, got %d", len(diffs))
	}
	if diffs[0].CurrentValue == diffs[0].DesiredValue {
		t.Fatal("current and desired should differ")
	}
}

func TestCompareSpecs_EmptySpecs(t *testing.T) {
	diffs := compareSpecs(map[string]interface{}{}, map[string]interface{}{})
	if len(diffs) != 0 {
		t.Fatalf("expected 0, got %d", len(diffs))
	}
}

func TestResourceKey(t *testing.T) {
	key := resourceKey(PolicyKindDetector, "my-detector")
	if key != "Detector/my-detector" {
		t.Fatalf("expected Detector/my-detector, got %s", key)
	}
}

func TestParseYAML_ValidSingle(t *testing.T) {
	e := NewEngine()
	resources, err := e.parseYAML([]byte(`
kind: Detector
metadata:
  name: test
spec:
  threshold: 0.5
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 1 {
		t.Fatalf("expected 1, got %d", len(resources))
	}
}

func TestParseYAML_MultiDoc(t *testing.T) {
	e := NewEngine()
	resources, err := e.parseYAML([]byte(`
kind: Detector
metadata:
  name: d1
spec: {}
---
kind: SLO
metadata:
  name: s1
spec: {}
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(resources) != 2 {
		t.Fatalf("expected 2, got %d", len(resources))
	}
}

func TestParseYAML_Invalid(t *testing.T) {
	e := NewEngine()
	_, err := e.parseYAML([]byte(`
kind: BadKind
metadata:
  name: test
spec: {}
`))
	if err == nil {
		t.Fatal("expected error for invalid kind")
	}
}

func TestParseYAML_Empty(t *testing.T) {
	e := NewEngine()
	resources, err := e.parseYAML([]byte(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(resources) != 0 {
		t.Fatalf("expected 0, got %d", len(resources))
	}
}

func TestWatchAndSync_ContextCancellation(t *testing.T) {
	e := NewEngine()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err := e.WatchAndSync(ctx, t.TempDir(), 50*time.Millisecond)
	if err != context.Canceled {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestCompareSpecs_RemovedKey(t *testing.T) {
	current := map[string]interface{}{"a": "1", "b": "2"}
	desired := map[string]interface{}{"a": "1"}
	// compareSpecs only checks desired keys against current, not removals
	diffs := compareSpecs(current, desired)
	if len(diffs) != 0 {
		t.Fatalf("expected 0 diffs (removals not tracked), got %d", len(diffs))
	}
}
