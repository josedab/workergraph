// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// --- RuntimeManager tests ---

func TestRuntimeManager_LoadUnloadLifecycle(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "test-plugin", Version: "1.0.0",
		Type: PluginTypeAdapter, Author: "test", Checksum: "a0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	rm := NewRuntimeManager(reg, RuntimeConfig{Sandbox: DefaultSandboxPolicy()})

	err := rm.LoadPlugin("test-plugin", "1.0.0", nil)
	if err != nil {
		t.Fatalf("LoadPlugin: %v", err)
	}

	inst, ok := rm.GetInstance("test-plugin", "1.0.0")
	if !ok {
		t.Fatal("expected loaded instance")
	}
	if inst.State != PluginStateRunning {
		t.Fatalf("expected running, got %s", inst.State)
	}

	err = rm.UnloadPlugin("test-plugin", "1.0.0")
	if err != nil {
		t.Fatalf("UnloadPlugin: %v", err)
	}

	_, ok = rm.GetInstance("test-plugin", "1.0.0")
	if ok {
		t.Fatal("instance should be removed after unload")
	}
}

func TestRuntimeManager_LoadPlugin_NotRegistered(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	rm := NewRuntimeManager(reg, RuntimeConfig{})

	err := rm.LoadPlugin("nonexistent", "1.0.0", nil)
	if err == nil {
		t.Fatal("expected error for unregistered plugin")
	}
}

func TestRuntimeManager_LoadPlugin_AlreadyRunning(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "test", Version: "1.0.0",
		Type: PluginTypeDetector, Author: "test", Checksum: "b0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.LoadPlugin("test", "1.0.0", nil)

	err := rm.LoadPlugin("test", "1.0.0", nil)
	if err == nil {
		t.Fatal("expected error for already running plugin")
	}
}

func TestRuntimeManager_UnloadPlugin_NotLoaded(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	rm := NewRuntimeManager(reg, RuntimeConfig{})

	err := rm.UnloadPlugin("nonexistent", "1.0.0")
	if err == nil {
		t.Fatal("expected error for unloaded plugin")
	}
}

func TestRuntimeManager_WithLoader(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "loader-test", Version: "1.0.0",
		Type: PluginTypeNotifier, Author: "test", Checksum: "c0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	loader := NewInProcessLoader()
	initCalled := false
	loader.RegisterHooks("loader-test", PluginHooks{
		Init: func(config map[string]string) error {
			initCalled = true
			return nil
		},
		Health: func() (bool, string) { return true, "ok" },
	})

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.SetLoader(loader)

	err := rm.LoadPlugin("loader-test", "1.0.0", nil)
	if err != nil {
		t.Fatalf("LoadPlugin: %v", err)
	}
	if !initCalled {
		t.Fatal("loader Init should have been called")
	}
}

func TestRuntimeManager_LoaderError(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "error-plugin", Version: "1.0.0",
		Type: PluginTypeAdapter, Author: "test", Checksum: "d0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	loader := NewInProcessLoader()
	loader.RegisterHooks("error-plugin", PluginHooks{
		Init: func(config map[string]string) error {
			return errors.New("init failed")
		},
	})

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.SetLoader(loader)

	err := rm.LoadPlugin("error-plugin", "1.0.0", nil)
	if err == nil {
		t.Fatal("expected error from loader")
	}

	inst, ok := rm.GetInstance("error-plugin", "1.0.0")
	if !ok {
		t.Fatal("instance should exist even on error")
	}
	if inst.State != PluginStateError {
		t.Fatalf("expected error state, got %s", inst.State)
	}
}

func TestRuntimeManager_HealthCheck(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "health-test", Version: "1.0.0",
		Type: PluginTypeDetector, Author: "test", Checksum: "e0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	loader := NewInProcessLoader()
	loader.RegisterHooks("health-test", PluginHooks{
		Health: func() (bool, string) { return true, "healthy" },
	})

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.SetLoader(loader)
	rm.LoadPlugin("health-test", "1.0.0", nil)

	results := rm.HealthCheck()
	if len(results) == 0 {
		t.Fatal("expected health check results")
	}
	for _, inst := range results {
		if !inst.HealthOK {
			t.Fatalf("expected healthy, got error: %s", inst.ErrorMsg)
		}
	}
}

func TestRuntimeManager_HealthCheck_Unhealthy(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{
		Name: "unhealthy", Version: "1.0.0",
		Type: PluginTypeAdapter, Author: "test", Checksum: "f0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde",
	}, nil)

	loader := NewInProcessLoader()
	loader.RegisterHooks("unhealthy", PluginHooks{
		Health: func() (bool, string) { return false, "connection lost" },
	})

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.SetLoader(loader)
	rm.LoadPlugin("unhealthy", "1.0.0", nil)

	results := rm.HealthCheck()
	for _, inst := range results {
		if inst.HealthOK {
			t.Fatal("expected unhealthy")
		}
		if inst.ErrorMsg != "connection lost" {
			t.Fatalf("expected 'connection lost', got %q", inst.ErrorMsg)
		}
	}
}

func TestRuntimeManager_ListLoaded(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{Name: "alpha", Version: "1.0.0", Type: PluginTypeAdapter, Author: "test", Checksum: "a0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde"}, nil)
	reg.Install(&Manifest{Name: "bravo", Version: "1.0.0", Type: PluginTypeDetector, Author: "test", Checksum: "b0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde"}, nil)

	rm := NewRuntimeManager(reg, RuntimeConfig{})
	rm.LoadPlugin("alpha", "1.0.0", nil)
	rm.LoadPlugin("bravo", "1.0.0", nil)

	loaded := rm.ListLoaded()
	if len(loaded) != 2 {
		t.Fatalf("expected 2 loaded, got %d", len(loaded))
	}
	// Should be sorted by name
	if loaded[0].Manifest.Name != "alpha" {
		t.Fatalf("expected alpha first, got %s", loaded[0].Manifest.Name)
	}
}

func TestRuntimeManager_RunHealthLoop(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	rm := NewRuntimeManager(reg, RuntimeConfig{})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// RunHealthLoop should exit when context is cancelled
	done := make(chan struct{})
	go func() {
		rm.RunHealthLoop(ctx)
		close(done)
	}()

	select {
	case <-done:
		// success
	case <-time.After(30 * time.Second):
		t.Fatal("RunHealthLoop should exit on context cancellation")
	}
}

// --- SandboxPolicy tests ---

func TestDefaultSandboxPolicy(t *testing.T) {
	t.Parallel()
	policy := DefaultSandboxPolicy()
	if policy.AllowNetwork {
		t.Fatal("default policy should deny network")
	}
	if policy.AllowFilesystem {
		t.Fatal("default policy should deny filesystem")
	}
	if policy.MaxMemoryMB != 256 {
		t.Fatalf("expected 256MB, got %d", policy.MaxMemoryMB)
	}
	if policy.MaxCPUPercent != 50 {
		t.Fatalf("expected 50%%, got %d", policy.MaxCPUPercent)
	}
	if policy.TimeoutSeconds != 30 {
		t.Fatalf("expected 30s, got %d", policy.TimeoutSeconds)
	}
}

// --- ConformanceSuite tests ---

func TestConformanceSuite_ValidManifest(t *testing.T) {
	t.Parallel()
	suite := NewConformanceSuite()
	manifest := &Manifest{
		Name:     "test-plugin",
		Version:  "1.0.0",
		Type:     PluginTypeAdapter,
		Checksum: "a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1",
	}

	results := suite.Run(context.Background(), manifest, nil)
	if len(results) == 0 {
		t.Fatal("expected conformance results")
	}

	passed, failed, _, allReq := suite.Summary(results)
	if passed == 0 {
		t.Fatal("expected at least some tests to pass")
	}
	_ = failed
	_ = allReq
}

func TestConformanceSuite_NilManifest(t *testing.T) {
	t.Parallel()
	suite := NewConformanceSuite()

	results := suite.Run(context.Background(), nil, nil)
	_, failed, _, allReq := suite.Summary(results)

	if allReq {
		t.Fatal("nil manifest should fail required tests")
	}
	if failed == 0 {
		t.Fatal("expected failures for nil manifest")
	}
}

func TestConformanceSuite_InvalidType(t *testing.T) {
	t.Parallel()
	suite := NewConformanceSuite()
	manifest := &Manifest{
		Name:    "test",
		Version: "1.0.0",
		Type:    PluginType("invalid"),
	}

	results := suite.Run(context.Background(), manifest, nil)
	for _, r := range results {
		if r.Test.Name == "manifest_type" && r.Passed {
			t.Fatal("invalid type should fail manifest_type test")
		}
	}
}

func TestConformanceSuite_WithLoader(t *testing.T) {
	t.Parallel()
	suite := NewConformanceSuite()
	manifest := &Manifest{
		Name:     "loaded-plugin",
		Version:  "1.0.0",
		Type:     PluginTypeAdapter,
		Checksum: "a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1c2d3e4f5a0b1",
	}

	loader := NewInProcessLoader()

	results := suite.Run(context.Background(), manifest, loader)
	passed, _, _, _ := suite.Summary(results)
	if passed == 0 {
		t.Fatal("expected some tests to pass with loader")
	}
}

func TestConformanceSuite_Summary(t *testing.T) {
	t.Parallel()
	suite := NewConformanceSuite()
	results := []ConformanceResult{
		{Test: ConformanceTest{Required: true}, Passed: true},
		{Test: ConformanceTest{Required: true}, Passed: true},
		{Test: ConformanceTest{Required: true}, Passed: false},
		{Test: ConformanceTest{Required: false}, Passed: false},
	}

	passed, failed, skipped, allReq := suite.Summary(results)
	if passed != 2 {
		t.Fatalf("expected 2 passed, got %d", passed)
	}
	if failed != 1 {
		t.Fatalf("expected 1 failed, got %d", failed)
	}
	if skipped != 1 {
		t.Fatalf("expected 1 skipped, got %d", skipped)
	}
	if allReq {
		t.Fatal("allRequired should be false with a required failure")
	}
}

// --- InProcessLoader tests ---

func TestInProcessLoader_Load(t *testing.T) {
	t.Parallel()
	loader := NewInProcessLoader()

	initCalled := false
	loader.RegisterHooks("test", PluginHooks{
		Init: func(config map[string]string) error {
			initCalled = true
			return nil
		},
	})

	err := loader.Load(&Manifest{Name: "test"}, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !initCalled {
		t.Fatal("Init hook should be called")
	}
}

func TestInProcessLoader_LoadNoHooks(t *testing.T) {
	t.Parallel()
	loader := NewInProcessLoader()
	err := loader.Load(&Manifest{Name: "no-hooks"}, nil)
	if err != nil {
		t.Fatalf("Load without hooks should succeed: %v", err)
	}
}

func TestInProcessLoader_Health(t *testing.T) {
	t.Parallel()
	loader := NewInProcessLoader()
	loader.RegisterHooks("test", PluginHooks{
		Health: func() (bool, string) { return true, "all good" },
	})

	ok, msg := loader.Health("test")
	if !ok {
		t.Fatal("expected healthy")
	}
	if msg != "all good" {
		t.Fatalf("expected 'all good', got %q", msg)
	}
}

func TestInProcessLoader_Health_NoHooks(t *testing.T) {
	t.Parallel()
	loader := NewInProcessLoader()
	ok, _ := loader.Health("unknown")
	if !ok {
		t.Fatal("expected true for unknown plugin (no health check)")
	}
}

func TestInProcessLoader_Unload(t *testing.T) {
	t.Parallel()
	loader := NewInProcessLoader()

	stopped := false
	loader.RegisterHooks("test", PluginHooks{
		Stop: func() error {
			stopped = true
			return nil
		},
	})

	err := loader.Unload("test")
	if err != nil {
		t.Fatalf("Unload: %v", err)
	}
	if !stopped {
		t.Fatal("Stop hook should be called")
	}
}

// --- Concurrent access tests ---

func TestRuntimeManager_ConcurrentAccess(t *testing.T) {
	t.Parallel()
	reg := NewRegistry()
	reg.Install(&Manifest{Name: "conc", Version: "1.0.0", Type: PluginTypeAdapter, Author: "test", Checksum: "a0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcde"}, nil)

	rm := NewRuntimeManager(reg, RuntimeConfig{})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = rm.LoadPlugin("conc", "1.0.0", nil)
			rm.ListLoaded()
			rm.GetInstance("conc", "1.0.0")
			rm.HealthCheck()
		}()
	}
	wg.Wait()
}

// --- Scaffold tests ---

func TestScaffold_MissingName(t *testing.T) {
	t.Parallel()
	err := Scaffold(ScaffoldConfig{Type: PluginTypeAdapter})
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestScaffold_InvalidType(t *testing.T) {
	t.Parallel()
	err := Scaffold(ScaffoldConfig{Name: "test", Type: PluginType("invalid")})
	if err == nil {
		t.Fatal("expected error for invalid type")
	}
}

func TestScaffold_DefaultLanguage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	err := Scaffold(ScaffoldConfig{
		Name:      "test-plugin",
		Type:      PluginTypeAdapter,
		OutputDir: dir,
	})
	if err != nil {
		t.Fatalf("Scaffold: %v", err)
	}
}
