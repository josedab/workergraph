// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// PluginState represents the lifecycle state of a loaded plugin.
type PluginState string

const (
	PluginStateUnloaded    PluginState = "unloaded"
	PluginStateInitializing PluginState = "initializing"
	PluginStateRunning     PluginState = "running"
	PluginStateStopped     PluginState = "stopped"
	PluginStateError       PluginState = "error"
)

// PluginInstance represents a loaded and running plugin.
type PluginInstance struct {
	Manifest    *Manifest   `json:"manifest"`
	State       PluginState `json:"state"`
	LoadedAt    time.Time   `json:"loaded_at"`
	LastHealthAt time.Time  `json:"last_health_at"`
	HealthOK    bool        `json:"health_ok"`
	ErrorMsg    string      `json:"error_msg,omitempty"`
	Config      map[string]string `json:"config,omitempty"`
}

// PluginLoader defines the interface for loading plugins dynamically.
type PluginLoader interface {
	Load(manifest *Manifest, config map[string]string) error
	Unload(name string) error
	Health(name string) (bool, string)
}

// SandboxPolicy defines security constraints for plugin execution.
type SandboxPolicy struct {
	AllowNetwork    bool     `json:"allow_network" yaml:"allow_network"`
	AllowFilesystem bool     `json:"allow_filesystem" yaml:"allow_filesystem"`
	AllowedHosts    []string `json:"allowed_hosts" yaml:"allowed_hosts"`
	MaxMemoryMB     int      `json:"max_memory_mb" yaml:"max_memory_mb"`
	MaxCPUPercent   int      `json:"max_cpu_percent" yaml:"max_cpu_percent"`
	TimeoutSeconds  int      `json:"timeout_seconds" yaml:"timeout_seconds"`
}

// DefaultSandboxPolicy returns a restrictive default sandbox policy.
func DefaultSandboxPolicy() SandboxPolicy {
	return SandboxPolicy{
		AllowNetwork:    false,
		AllowFilesystem: false,
		MaxMemoryMB:     256,
		MaxCPUPercent:   50,
		TimeoutSeconds:  30,
	}
}

// RuntimeManager manages the full plugin lifecycle including loading,
// health checking, and sandboxing.
type RuntimeManager struct {
	mu          sync.RWMutex
	registry    *Registry
	instances   map[string]*PluginInstance
	sandbox     SandboxPolicy
	loader      PluginLoader
	autoUpdate  bool
}

// RuntimeConfig configures the plugin runtime manager.
type RuntimeConfig struct {
	Sandbox    SandboxPolicy `yaml:"sandbox" json:"sandbox"`
	AutoUpdate bool          `yaml:"auto_update" json:"auto_update"`
}

// NewRuntimeManager creates a plugin runtime manager.
func NewRuntimeManager(registry *Registry, cfg RuntimeConfig) *RuntimeManager {
	return &RuntimeManager{
		registry:   registry,
		instances:  make(map[string]*PluginInstance),
		sandbox:    cfg.Sandbox,
		autoUpdate: cfg.AutoUpdate,
	}
}

// SetLoader sets the plugin loader implementation.
func (rm *RuntimeManager) SetLoader(loader PluginLoader) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.loader = loader
}

// LoadPlugin loads and initializes a plugin by name and version.
func (rm *RuntimeManager) LoadPlugin(name, version string, config map[string]string) error {
	manifest, err := rm.registry.Get(name, version)
	if err != nil {
		return fmt.Errorf("plugin runtime: %w", err)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()

	key := pluginKey(name, version)
	if inst, ok := rm.instances[key]; ok && inst.State == PluginStateRunning {
		return fmt.Errorf("plugin %s@%s already running", name, version)
	}

	instance := &PluginInstance{
		Manifest: manifest,
		State:    PluginStateInitializing,
		LoadedAt: time.Now().UTC(),
		Config:   config,
	}
	rm.instances[key] = instance

	// Execute sandboxed load if loader is set
	if rm.loader != nil {
		if err := rm.loader.Load(manifest, config); err != nil {
			instance.State = PluginStateError
			instance.ErrorMsg = err.Error()
			return fmt.Errorf("plugin runtime: load failed: %w", err)
		}
	}

	instance.State = PluginStateRunning
	instance.HealthOK = true
	instance.LastHealthAt = time.Now().UTC()

	slog.Info("plugin loaded",
		"name", name,
		"version", version,
		"type", manifest.Type,
	)
	return nil
}

// UnloadPlugin stops and unloads a plugin.
func (rm *RuntimeManager) UnloadPlugin(name, version string) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	key := pluginKey(name, version)
	instance, ok := rm.instances[key]
	if !ok {
		return fmt.Errorf("plugin %s@%s not loaded", name, version)
	}

	if rm.loader != nil {
		if err := rm.loader.Unload(name); err != nil {
			slog.Error("plugin unload failed", "name", name, "error", err)
		}
	}

	instance.State = PluginStateStopped
	delete(rm.instances, key)

	slog.Info("plugin unloaded", "name", name, "version", version)
	return nil
}

// HealthCheck runs health checks on all loaded plugins.
func (rm *RuntimeManager) HealthCheck() map[string]*PluginInstance {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	now := time.Now().UTC()
	for key, instance := range rm.instances {
		if instance.State != PluginStateRunning {
			continue
		}

		if rm.loader != nil {
			ok, msg := rm.loader.Health(instance.Manifest.Name)
			instance.HealthOK = ok
			instance.LastHealthAt = now
			if !ok {
				instance.ErrorMsg = msg
				slog.Warn("plugin health check failed",
					"plugin", key,
					"error", msg,
				)
			}
		} else {
			instance.HealthOK = true
			instance.LastHealthAt = now
		}
	}

	result := make(map[string]*PluginInstance, len(rm.instances))
	for k, v := range rm.instances {
		cp := *v
		result[k] = &cp
	}
	return result
}

// ListLoaded returns all loaded plugin instances.
func (rm *RuntimeManager) ListLoaded() []*PluginInstance {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	result := make([]*PluginInstance, 0, len(rm.instances))
	for _, inst := range rm.instances {
		cp := *inst
		result = append(result, &cp)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Manifest.Name < result[j].Manifest.Name
	})
	return result
}

// GetInstance returns a specific plugin instance.
func (rm *RuntimeManager) GetInstance(name, version string) (*PluginInstance, bool) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	key := pluginKey(name, version)
	inst, ok := rm.instances[key]
	if !ok {
		return nil, false
	}
	cp := *inst
	return &cp, true
}

// RunHealthLoop periodically checks plugin health.
func (rm *RuntimeManager) RunHealthLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			rm.HealthCheck()
		}
	}
}

// CheckUpdates checks the marketplace for available updates.
func (rm *RuntimeManager) CheckUpdates(marketplace *MarketplaceClient) []UpdateInfo {
	rm.mu.RLock()
	installed := make([]*PluginInstance, 0, len(rm.instances))
	for _, inst := range rm.instances {
		installed = append(installed, inst)
	}
	rm.mu.RUnlock()

	var updates []UpdateInfo
	index, err := marketplace.FetchIndex()
	if err != nil {
		return updates
	}

	for _, inst := range installed {
		for _, entry := range index.Plugins {
			if entry.Name == inst.Manifest.Name && entry.Version != inst.Manifest.Version {
				if compareVersions(entry.Version, inst.Manifest.Version) > 0 {
					updates = append(updates, UpdateInfo{
						Name:           entry.Name,
						CurrentVersion: inst.Manifest.Version,
						LatestVersion:  entry.Version,
						DownloadURL:    entry.DownloadURL,
						Changelog:      entry.Description,
					})
				}
			}
		}
	}

	return updates
}

// UpdateInfo describes an available plugin update.
type UpdateInfo struct {
	Name           string `json:"name"`
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	DownloadURL    string `json:"download_url"`
	Changelog      string `json:"changelog"`
}

// InProcessLoader is a simple plugin loader for in-process Go plugins.
type InProcessLoader struct {
	mu       sync.RWMutex
	plugins  map[string]PluginHooks
}

// PluginHooks defines the lifecycle hooks for an in-process plugin.
type PluginHooks struct {
	Init   func(config map[string]string) error
	Start  func(ctx context.Context) error
	Stop   func() error
	Health func() (bool, string)
}

// NewInProcessLoader creates an in-process plugin loader.
func NewInProcessLoader() *InProcessLoader {
	return &InProcessLoader{plugins: make(map[string]PluginHooks)}
}

// RegisterHooks registers lifecycle hooks for a plugin name.
func (l *InProcessLoader) RegisterHooks(name string, hooks PluginHooks) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.plugins[name] = hooks
}

func (l *InProcessLoader) Load(manifest *Manifest, config map[string]string) error {
	l.mu.RLock()
	hooks, ok := l.plugins[manifest.Name]
	l.mu.RUnlock()

	if !ok {
		// No hooks registered; plugin loaded as manifest-only
		return nil
	}

	if hooks.Init != nil {
		return hooks.Init(config)
	}
	return nil
}

func (l *InProcessLoader) Unload(name string) error {
	l.mu.RLock()
	hooks, ok := l.plugins[name]
	l.mu.RUnlock()

	if ok && hooks.Stop != nil {
		return hooks.Stop()
	}
	return nil
}

func (l *InProcessLoader) Health(name string) (bool, string) {
	l.mu.RLock()
	hooks, ok := l.plugins[name]
	l.mu.RUnlock()

	if !ok {
		return true, "no health check registered"
	}
	if hooks.Health != nil {
		return hooks.Health()
	}
	return true, "ok"
}
