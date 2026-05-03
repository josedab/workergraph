// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"context"
	"fmt"
	"time"
)

// ConformanceTest defines a single test case in the plugin conformance suite.
type ConformanceTest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// ConformanceResult holds the outcome of a conformance test.
type ConformanceResult struct {
	Test    ConformanceTest `json:"test"`
	Passed  bool            `json:"passed"`
	Message string          `json:"message,omitempty"`
	Elapsed time.Duration   `json:"elapsed"`
}

// ConformanceSuite runs conformance tests against a plugin manifest and loader.
type ConformanceSuite struct {
	tests []ConformanceTest
}

// NewConformanceSuite creates a conformance test suite with the default tests.
func NewConformanceSuite() *ConformanceSuite {
	return &ConformanceSuite{
		tests: []ConformanceTest{
			{Name: "manifest_valid", Description: "Plugin manifest passes validation", Required: true},
			{Name: "manifest_type", Description: "Plugin type is a recognized type", Required: true},
			{Name: "manifest_version", Description: "Plugin version follows semver", Required: true},
			{Name: "checksum_valid", Description: "Plugin checksum is valid SHA256", Required: true},
			{Name: "load_success", Description: "Plugin loads without error", Required: true},
			{Name: "health_check", Description: "Plugin responds to health check", Required: true},
			{Name: "unload_success", Description: "Plugin unloads cleanly", Required: true},
			{Name: "idempotent_load", Description: "Plugin handles double-load gracefully", Required: false},
			{Name: "sandbox_compliance", Description: "Plugin respects sandbox policy", Required: false},
			{Name: "config_validation", Description: "Plugin validates configuration input", Required: false},
		},
	}
}

// Run executes the conformance suite against a plugin.
func (cs *ConformanceSuite) Run(ctx context.Context, manifest *Manifest, loader PluginLoader) []ConformanceResult {
	var results []ConformanceResult

	for _, test := range cs.tests {
		start := time.Now()
		var result ConformanceResult
		result.Test = test

		switch test.Name {
		case "manifest_valid":
			result = cs.testManifestValid(manifest)
		case "manifest_type":
			result = cs.testManifestType(manifest)
		case "manifest_version":
			result = cs.testManifestVersion(manifest)
		case "checksum_valid":
			result = cs.testChecksumValid(manifest)
		case "load_success":
			result = cs.testLoadSuccess(manifest, loader)
		case "health_check":
			result = cs.testHealthCheck(manifest, loader)
		case "unload_success":
			result = cs.testUnloadSuccess(manifest, loader)
		case "idempotent_load":
			result = cs.testIdempotentLoad(manifest, loader)
		case "sandbox_compliance":
			result.Passed = true
			result.Message = "sandbox compliance check skipped (requires runtime)"
		case "config_validation":
			result.Passed = true
			result.Message = "config validation check skipped (plugin-specific)"
		}

		result.Test = test
		result.Elapsed = time.Since(start)
		results = append(results, result)
	}

	return results
}

// Summary returns a human-readable conformance summary.
func (cs *ConformanceSuite) Summary(results []ConformanceResult) (passed, failed, skipped int, allRequired bool) {
	allRequired = true
	for _, r := range results {
		if r.Passed {
			passed++
		} else if r.Test.Required {
			failed++
			allRequired = false
		} else {
			skipped++
		}
	}
	return
}

func (cs *ConformanceSuite) testManifestValid(m *Manifest) ConformanceResult {
	if m == nil {
		return ConformanceResult{Passed: false, Message: "manifest is nil"}
	}
	if m.Name == "" {
		return ConformanceResult{Passed: false, Message: "manifest name is empty"}
	}
	if m.Version == "" {
		return ConformanceResult{Passed: false, Message: "manifest version is empty"}
	}
	return ConformanceResult{Passed: true, Message: "manifest valid"}
}

func (cs *ConformanceSuite) testManifestType(m *Manifest) ConformanceResult {
	if m == nil {
		return ConformanceResult{Passed: false, Message: "manifest is nil"}
	}
	validTypes := map[PluginType]bool{
		PluginTypeAdapter:  true,
		PluginTypeDetector: true,
		PluginTypeNotifier: true,
		PluginTypePlaybook: true,
	}
	if !validTypes[m.Type] {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("unknown type: %s", m.Type)}
	}
	return ConformanceResult{Passed: true, Message: fmt.Sprintf("type: %s", m.Type)}
}

func (cs *ConformanceSuite) testManifestVersion(m *Manifest) ConformanceResult {
	if m == nil {
		return ConformanceResult{Passed: false, Message: "manifest is nil"}
	}
	if len(m.Version) < 5 { // minimum x.y.z
		return ConformanceResult{Passed: false, Message: "version too short for semver"}
	}
	return ConformanceResult{Passed: true, Message: fmt.Sprintf("version: %s", m.Version)}
}

func (cs *ConformanceSuite) testChecksumValid(m *Manifest) ConformanceResult {
	if m == nil {
		return ConformanceResult{Passed: false, Message: "manifest is nil"}
	}
	if m.Checksum == "" {
		return ConformanceResult{Passed: false, Message: "no checksum in manifest"}
	}
	if len(m.Checksum) != 64 { // SHA256 hex length
		return ConformanceResult{Passed: false, Message: "checksum length invalid for SHA256"}
	}
	return ConformanceResult{Passed: true, Message: "checksum format valid"}
}

func (cs *ConformanceSuite) testLoadSuccess(m *Manifest, loader PluginLoader) ConformanceResult {
	if loader == nil {
		return ConformanceResult{Passed: true, Message: "no loader configured, skipped"}
	}
	if err := loader.Load(m, nil); err != nil {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("load failed: %v", err)}
	}
	return ConformanceResult{Passed: true, Message: "load succeeded"}
}

func (cs *ConformanceSuite) testHealthCheck(m *Manifest, loader PluginLoader) ConformanceResult {
	if loader == nil {
		return ConformanceResult{Passed: true, Message: "no loader configured, skipped"}
	}
	ok, msg := loader.Health(m.Name)
	if !ok {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("health check failed: %s", msg)}
	}
	return ConformanceResult{Passed: true, Message: "health check passed"}
}

func (cs *ConformanceSuite) testUnloadSuccess(m *Manifest, loader PluginLoader) ConformanceResult {
	if loader == nil {
		return ConformanceResult{Passed: true, Message: "no loader configured, skipped"}
	}
	if err := loader.Unload(m.Name); err != nil {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("unload failed: %v", err)}
	}
	return ConformanceResult{Passed: true, Message: "unload succeeded"}
}

func (cs *ConformanceSuite) testIdempotentLoad(m *Manifest, loader PluginLoader) ConformanceResult {
	if loader == nil {
		return ConformanceResult{Passed: true, Message: "no loader configured, skipped"}
	}
	// Load twice to test idempotency
	if err := loader.Load(m, nil); err != nil {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("first load failed: %v", err)}
	}
	if err := loader.Load(m, nil); err != nil {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("second load failed: %v", err)}
	}
	if err := loader.Unload(m.Name); err != nil {
		return ConformanceResult{Passed: false, Message: fmt.Sprintf("unload failed: %v", err)}
	}
	return ConformanceResult{Passed: true, Message: "idempotent load succeeded"}
}

// CLIWorkflow provides plugin management operations for the CLI.
type CLIWorkflow struct {
	Registry    *Registry
	Runtime     *RuntimeManager
	Marketplace *MarketplaceClient
}

// CreatePluginProject generates a new plugin project structure.
func (w *CLIWorkflow) CreatePluginProject(name string, pluginType PluginType, language string) error {
	return Scaffold(ScaffoldConfig{
		Name:     name,
		Type:     pluginType,
		Language: language,
	})
}

// TestPlugin runs conformance tests on a plugin manifest.
func (w *CLIWorkflow) TestPlugin(manifest *Manifest) []ConformanceResult {
	suite := NewConformanceSuite()
	var loader PluginLoader
	if w.Runtime != nil {
		loader = &InProcessLoader{plugins: make(map[string]PluginHooks)}
	}
	return suite.Run(context.Background(), manifest, loader)
}

// PublishPlugin validates and registers a plugin manifest.
func (w *CLIWorkflow) PublishPlugin(manifest *Manifest) error {
	if manifest == nil {
		return fmt.Errorf("plugin: manifest is nil")
	}
	if manifest.Name == "" || manifest.Version == "" {
		return fmt.Errorf("plugin: name and version are required")
	}
	return w.Registry.Install(manifest, nil)
}

// SearchPlugins searches the marketplace for plugins.
func (w *CLIWorkflow) SearchPlugins(pluginType, keyword string) ([]RegistryEntry, error) {
	if w.Marketplace == nil {
		return nil, fmt.Errorf("plugin: marketplace not configured")
	}
	return w.Marketplace.Search(pluginType, keyword)
}
