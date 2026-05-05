// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package gitops_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/gitops"
)

// --- ValidateExtended tests ---

func TestValidateExtended_ValidKinds(t *testing.T) {
	t.Parallel()
	validKinds := []gitops.PolicyKind{
		gitops.PolicyKindDetector,
		gitops.PolicyKindPlaybook,
		gitops.PolicyKindSLO,
		gitops.PolicyKindRouting,
		gitops.PolicyKindBaseline,
		gitops.PolicyKindAdapter,
		gitops.PolicyKindAlertRule,
	}

	for _, kind := range validKinds {
		t.Run(string(kind), func(t *testing.T) {
			r := gitops.PolicyResource{
				Kind:     kind,
				Metadata: gitops.PolicyMetadata{Name: "test-resource"},
			}
			err := gitops.ValidateExtended(r)
			assert.NoError(t, err)
		})
	}
}

func TestValidateExtended_UnknownKind(t *testing.T) {
	t.Parallel()
	r := gitops.PolicyResource{
		Kind:     gitops.PolicyKind("InvalidKind"),
		Metadata: gitops.PolicyMetadata{Name: "test"},
	}
	err := gitops.ValidateExtended(r)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unknown resource kind")
}

func TestValidateExtended_MissingName(t *testing.T) {
	t.Parallel()
	r := gitops.PolicyResource{
		Kind:     gitops.PolicyKindDetector,
		Metadata: gitops.PolicyMetadata{Name: ""},
	}
	err := gitops.ValidateExtended(r)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "name is required")
}

// --- GetSchemas tests ---

func TestGetSchemas_AllKinds(t *testing.T) {
	t.Parallel()
	schemas := gitops.GetSchemas()
	assert.GreaterOrEqual(t, len(schemas), 6)

	kindSet := make(map[gitops.PolicyKind]bool)
	for _, schema := range schemas {
		assert.NotEmpty(t, string(schema.Kind))
		assert.NotEmpty(t, schema.Version)
		assert.NotEmpty(t, schema.Description)
		assert.NotEmpty(t, schema.Properties)
		kindSet[schema.Kind] = true
	}

	// Verify all expected kinds have schemas
	assert.True(t, kindSet[gitops.PolicyKindDetector])
	assert.True(t, kindSet[gitops.PolicyKindPlaybook])
	assert.True(t, kindSet[gitops.PolicyKindSLO])
	assert.True(t, kindSet[gitops.PolicyKindRouting])
	assert.True(t, kindSet[gitops.PolicyKindAdapter])
	assert.True(t, kindSet[gitops.PolicyKindAlertRule])
}

// --- ExportState tests ---

func TestExportState_EmptyStore(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	data, err := engine.ExportState()
	require.NoError(t, err)
	assert.Contains(t, string(data), "[")
}

func TestExportState_WithResources(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	resources := []gitops.PolicyResource{{
		APIVersion: "workergraph.io/v1",
		Kind:       gitops.PolicyKindDetector,
		Metadata:   gitops.PolicyMetadata{Name: "backlog-detector"},
		Spec:       map[string]interface{}{"type": "backlog", "threshold": 100},
	}}
	engine.Apply(resources, false)

	data, err := engine.ExportState()
	require.NoError(t, err)
	assert.Contains(t, string(data), "backlog-detector")
	assert.Contains(t, string(data), "Detector")
}

// --- Plan tests ---

func TestPlan_EmptyDirectory(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	result, err := engine.Plan(t.TempDir())
	require.NoError(t, err)
	assert.True(t, result.DryRun)
	assert.Empty(t, result.Changes)
}

func TestPlan_WithYAMLFiles(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	// First apply some resources
	resources := []gitops.PolicyResource{{
		APIVersion: "workergraph.io/v1",
		Kind:       gitops.PolicyKindSLO,
		Metadata:   gitops.PolicyMetadata{Name: "latency-slo"},
		Spec:       map[string]interface{}{"target": 0.999, "metric": "latency_p99"},
	}}
	engine.Apply(resources, false)

	// Plan against empty dir should show no changes from the dir
	result, err := engine.Plan(t.TempDir())
	require.NoError(t, err)
	assert.True(t, result.DryRun)
}

// --- BulkApply tests ---

func TestBulkApply_EmptyDirs(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	result, err := engine.BulkApply([]string{t.TempDir()}, true)
	require.NoError(t, err)
	assert.NotNil(t, result)
}

func TestBulkApply_MultipleDirs(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	dir1 := t.TempDir()
	dir2 := t.TempDir()

	result, err := engine.BulkApply([]string{dir1, dir2}, true)
	require.NoError(t, err)
	assert.NotNil(t, result)
}

// --- DriftDetector tests ---

func TestDriftDetector_Check(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()

	dir := t.TempDir()
	dd := gitops.NewDriftDetector(engine, dir, 0)

	result, err := dd.Check()
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.True(t, result.InSync, "empty dir should be in sync")
	assert.NotNil(t, dd.LastResult())
}

func TestDriftDetector_DefaultInterval(t *testing.T) {
	t.Parallel()
	engine := gitops.NewEngine()
	dd := gitops.NewDriftDetector(engine, t.TempDir(), 0)
	assert.NotNil(t, dd)
	assert.Nil(t, dd.LastResult())
}
