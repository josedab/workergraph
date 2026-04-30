// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package plugin provides a runtime for loading and managing WorkerGraph plugins.
package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// PluginType identifies the category of a plugin.
type PluginType string

const (
	PluginTypeAdapter  PluginType = "adapter"
	PluginTypeDetector PluginType = "detector"
	PluginTypeNotifier PluginType = "notifier"
	PluginTypePlaybook PluginType = "playbook"
)

// Manifest describes a plugin's metadata and compatibility requirements.
type Manifest struct {
	Name          string     `yaml:"name" json:"name"`
	Version       string     `yaml:"version" json:"version"`
	Type          PluginType `yaml:"type" json:"type"`
	Description   string     `yaml:"description" json:"description"`
	Author        string     `yaml:"author" json:"author"`
	License       string     `yaml:"license" json:"license"`
	Repository    string     `yaml:"repository" json:"repository"`
	Homepage      string     `yaml:"homepage,omitempty" json:"homepage,omitempty"`
	MinVersion    string     `yaml:"min_version" json:"min_version"`
	Compatibility []string   `yaml:"compatibility" json:"compatibility"`
	Checksum      string     `yaml:"checksum,omitempty" json:"checksum,omitempty"`
	Verified      bool       `yaml:"verified,omitempty" json:"verified,omitempty"`
	InstalledAt   time.Time  `yaml:"-" json:"installed_at,omitempty"`
}

// ParseManifest parses a YAML plugin manifest.
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("plugin: failed to parse manifest: %w", err)
	}
	return &m, nil
}

// Validate checks that a manifest is well-formed.
func (m *Manifest) Validate() error {
	var errs []string
	if m.Name == "" {
		errs = append(errs, "name is required")
	}
	if m.Version == "" {
		errs = append(errs, "version is required")
	}
	if m.Type == "" {
		errs = append(errs, "type is required")
	} else {
		switch m.Type {
		case PluginTypeAdapter, PluginTypeDetector, PluginTypeNotifier, PluginTypePlaybook:
		default:
			errs = append(errs, fmt.Sprintf("invalid type %q; must be one of: adapter, detector, notifier, playbook", m.Type))
		}
	}
	if m.Author == "" {
		errs = append(errs, "author is required")
	}
	if len(errs) > 0 {
		return fmt.Errorf("plugin manifest validation: %s", strings.Join(errs, "; "))
	}
	return nil
}

// ComputeChecksum generates a SHA256 checksum for the given data.
func ComputeChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// VerifyChecksum checks if data matches the expected checksum.
func VerifyChecksum(data []byte, expected string) bool {
	return ComputeChecksum(data) == expected
}

// Registry manages installed plugins.
type Registry struct {
	mu      sync.RWMutex
	plugins map[string]*Manifest
}

// NewRegistry creates a new plugin registry.
func NewRegistry() *Registry {
	return &Registry{plugins: make(map[string]*Manifest)}
}

// Install adds a plugin to the registry after validation and checksum verification.
func (r *Registry) Install(manifest *Manifest, data []byte) error {
	if err := manifest.Validate(); err != nil {
		return err
	}

	if manifest.Checksum != "" && len(data) > 0 {
		if !VerifyChecksum(data, manifest.Checksum) {
			return errors.New("plugin: checksum verification failed")
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	key := pluginKey(manifest.Name, manifest.Version)
	if _, exists := r.plugins[key]; exists {
		return fmt.Errorf("plugin %s@%s already installed", manifest.Name, manifest.Version)
	}

	manifest.InstalledAt = time.Now().UTC()
	r.plugins[key] = manifest
	return nil
}

// Remove uninstalls a plugin from the registry.
func (r *Registry) Remove(name, version string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := pluginKey(name, version)
	if _, exists := r.plugins[key]; !exists {
		return fmt.Errorf("plugin %s@%s not installed", name, version)
	}
	delete(r.plugins, key)
	return nil
}

// Get retrieves a plugin by name and version.
func (r *Registry) Get(name, version string) (*Manifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	key := pluginKey(name, version)
	m, ok := r.plugins[key]
	if !ok {
		return nil, fmt.Errorf("plugin %s@%s not found", name, version)
	}
	return m, nil
}

// List returns all installed plugins sorted by name.
func (r *Registry) List() []*Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Manifest, 0, len(r.plugins))
	for _, m := range r.plugins {
		result = append(result, m)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Name == result[j].Name {
			return result[i].Version < result[j].Version
		}
		return result[i].Name < result[j].Name
	})
	return result
}

// Search filters plugins by type and/or keyword.
func (r *Registry) Search(pluginType PluginType, keyword string) []*Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []*Manifest
	keyword = strings.ToLower(keyword)
	for _, m := range r.plugins {
		if pluginType != "" && m.Type != pluginType {
			continue
		}
		if keyword != "" {
			if !strings.Contains(strings.ToLower(m.Name), keyword) &&
				!strings.Contains(strings.ToLower(m.Description), keyword) {
				continue
			}
		}
		result = append(result, m)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

func pluginKey(name, version string) string {
	return name + "@" + version
}
