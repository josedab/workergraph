// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/workergraph/workergraph/internal/plugin"
)

func TestScaffold_GoPlugin(t *testing.T) {
	dir := t.TempDir()
	outputDir := filepath.Join(dir, "my-adapter")

	err := plugin.Scaffold(plugin.ScaffoldConfig{
		Name:        "my-adapter",
		Type:        plugin.PluginTypeAdapter,
		Author:      "test-author",
		Description: "A test adapter plugin",
		OutputDir:   outputDir,
		Language:    "go",
	})
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}

	// Verify files were created
	expectedFiles := []string{"plugin.yaml", "main.go", "main_test.go", "README.md"}
	for _, f := range expectedFiles {
		path := filepath.Join(outputDir, f)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("expected file %s to exist", f)
		}
	}
}

func TestScaffold_NodePlugin(t *testing.T) {
	dir := t.TempDir()
	outputDir := filepath.Join(dir, "my-notifier")

	err := plugin.Scaffold(plugin.ScaffoldConfig{
		Name:        "my-notifier",
		Type:        plugin.PluginTypeNotifier,
		Author:      "test-author",
		Description: "A test notifier plugin",
		OutputDir:   outputDir,
		Language:    "node",
	})
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}

	expectedFiles := []string{"plugin.yaml", "index.ts", "package.json", "README.md"}
	for _, f := range expectedFiles {
		path := filepath.Join(outputDir, f)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("expected file %s to exist", f)
		}
	}
}

func TestScaffold_PythonPlugin(t *testing.T) {
	dir := t.TempDir()
	outputDir := filepath.Join(dir, "my-detector")

	err := plugin.Scaffold(plugin.ScaffoldConfig{
		Name:        "my-detector",
		Type:        plugin.PluginTypeDetector,
		Author:      "test-author",
		Description: "A test detector plugin",
		OutputDir:   outputDir,
		Language:    "python",
	})
	if err != nil {
		t.Fatalf("scaffold: %v", err)
	}

	path := filepath.Join(outputDir, "plugin.py")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Error("expected plugin.py to exist")
	}
}

func TestScaffold_Validation(t *testing.T) {
	err := plugin.Scaffold(plugin.ScaffoldConfig{Name: "", Type: plugin.PluginTypeAdapter})
	if err == nil {
		t.Error("expected error for empty name")
	}

	err = plugin.Scaffold(plugin.ScaffoldConfig{Name: "test", Type: "invalid"})
	if err == nil {
		t.Error("expected error for invalid type")
	}
}

func TestValidateManifestFile(t *testing.T) {
	dir := t.TempDir()

	// Create valid manifest
	manifestPath := filepath.Join(dir, "plugin.yaml")
	os.WriteFile(manifestPath, []byte(`
name: test-plugin
version: 1.0.0
type: adapter
description: A test plugin
author: test-author
license: Apache-2.0
repository: https://github.com/test/test
min_version: "1.0.0"
`), 0o644)

	m, warnings, err := plugin.ValidateManifestFile(manifestPath)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if m.Name != "test-plugin" {
		t.Errorf("expected name test-plugin, got %s", m.Name)
	}
	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}
}

func TestValidateManifestFile_Invalid(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "plugin.yaml")
	os.WriteFile(manifestPath, []byte(`
version: 1.0.0
type: adapter
`), 0o644)

	_, _, err := plugin.ValidateManifestFile(manifestPath)
	if err == nil {
		t.Error("expected error for missing name")
	}
}
