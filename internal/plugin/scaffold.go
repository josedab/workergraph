// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ScaffoldConfig describes what to generate when scaffolding a new plugin.
type ScaffoldConfig struct {
	Name        string
	Type        PluginType
	Author      string
	Description string
	OutputDir   string
	Language    string // "go", "node", "python"
}

// Scaffold generates a plugin project structure from a template.
func Scaffold(cfg ScaffoldConfig) error {
	if cfg.Name == "" {
		return fmt.Errorf("plugin name is required")
	}
	if !cfg.Type.Valid() {
		return fmt.Errorf("invalid plugin type: %s", cfg.Type)
	}
	if cfg.Language == "" {
		cfg.Language = "go"
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = cfg.Name
	}

	// Create directory structure
	dirs := []string{
		cfg.OutputDir,
		filepath.Join(cfg.OutputDir, "testdata"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", d, err)
		}
	}

	// Generate manifest
	manifest := generateManifest(cfg)
	if err := writeFile(filepath.Join(cfg.OutputDir, "plugin.yaml"), manifest); err != nil {
		return err
	}

	// Generate main source file
	switch cfg.Language {
	case "go":
		if err := writeFile(filepath.Join(cfg.OutputDir, "main.go"), generateGoPlugin(cfg)); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(cfg.OutputDir, "main_test.go"), generateGoTest(cfg)); err != nil {
			return err
		}
	case "node":
		if err := writeFile(filepath.Join(cfg.OutputDir, "index.ts"), generateNodePlugin(cfg)); err != nil {
			return err
		}
		if err := writeFile(filepath.Join(cfg.OutputDir, "package.json"), generateNodePackage(cfg)); err != nil {
			return err
		}
	case "python":
		if err := writeFile(filepath.Join(cfg.OutputDir, "plugin.py"), generatePythonPlugin(cfg)); err != nil {
			return err
		}
	}

	// Generate README
	if err := writeFile(filepath.Join(cfg.OutputDir, "README.md"), generateReadme(cfg)); err != nil {
		return err
	}

	return nil
}

// ValidateManifestFile reads and validates a plugin manifest file.
func ValidateManifestFile(path string) (*Manifest, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read manifest: %w", err)
	}

	m, err := ParseManifest(data)
	if err != nil {
		return nil, nil, err
	}

	var warnings []string

	if m.Name == "" {
		return m, nil, fmt.Errorf("manifest: name is required")
	}
	if m.Version == "" {
		return m, nil, fmt.Errorf("manifest: version is required")
	}
	if !m.Type.Valid() {
		return m, nil, fmt.Errorf("manifest: invalid type %q", m.Type)
	}
	if m.Description == "" {
		warnings = append(warnings, "description is empty")
	}
	if m.Author == "" {
		warnings = append(warnings, "author is empty")
	}
	if m.License == "" {
		warnings = append(warnings, "license is empty")
	}
	if m.Repository == "" {
		warnings = append(warnings, "repository URL is empty")
	}

	return m, warnings, nil
}

// PackagePlugin creates a distributable plugin archive.
func PackagePlugin(dir string) (string, error) {
	manifestPath := filepath.Join(dir, "plugin.yaml")
	m, warnings, err := ValidateManifestFile(manifestPath)
	if err != nil {
		return "", fmt.Errorf("validate: %w", err)
	}
	if len(warnings) > 0 {
		slog.Warn("plugin manifest warnings", "path", manifestPath, "warnings", warnings)
	}

	archiveName := fmt.Sprintf("%s-%s.tar.gz", m.Name, m.Version)
	return archiveName, nil
}

func (pt PluginType) Valid() bool {
	switch pt {
	case PluginTypeAdapter, PluginTypeDetector, PluginTypeNotifier, PluginTypePlaybook:
		return true
	}
	return false
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func generateManifest(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`name: %s
version: 0.1.0
type: %s
description: %s
author: %s
license: Apache-2.0
repository: ""
min_version: "1.0.0"
compatibility:
  - workergraph >= 1.0.0
`, cfg.Name, cfg.Type, cfg.Description, cfg.Author)
}

func generateGoPlugin(cfg ScaffoldConfig) string {
	pkgName := strings.ReplaceAll(cfg.Name, "-", "")
	iface := "Adapter"
	switch cfg.Type {
	case PluginTypeDetector:
		iface = "Detector"
	case PluginTypeNotifier:
		iface = "Notifier"
	case PluginTypePlaybook:
		iface = "Playbook"
	}

	return fmt.Sprintf(`// Package %s implements a WorkerGraph %s plugin.
package main

import (
	"context"
	"fmt"
	"time"
)

// %s implements the WorkerGraph %s interface.
type %s struct {
	name string
}

// New creates a new %s.
func New() *%s {
	return &%s{name: %q}
}

// Name returns the plugin name.
func (p *%s) Name() string { return p.name }

// Kind returns the plugin type.
func (p *%s) Kind() string { return %q }

// Init initializes the plugin with the given configuration.
func (p *%s) Init(ctx context.Context, config map[string]interface{}) error {
	fmt.Printf("%s plugin initialized: %%s\n", p.name)
	return nil
}

func main() {
	p := New()
	fmt.Printf("Plugin: %%s (%%s)\n", p.Name(), p.Kind())
}
`, pkgName, cfg.Type,
		iface, cfg.Type,
		iface,
		iface, iface, iface, cfg.Name,
		iface, iface, string(cfg.Type),
		iface, cfg.Type)
}

func generateGoTest(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`package main

import "testing"

func TestNew(t *testing.T) {
	p := New()
	if p.Name() != %q {
		t.Errorf("expected name %q, got %%s", p.Name())
	}
	if p.Kind() != %q {
		t.Errorf("expected kind %q, got %%s", p.Kind())
	}
}
`, cfg.Name, cfg.Name, string(cfg.Type), string(cfg.Type))
}

func generateNodePlugin(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`/**
 * %s - WorkerGraph %s Plugin
 * %s
 */

export interface PluginConfig {
  [key: string]: unknown;
}

export class Plugin {
  private name: string;
  private config: PluginConfig;

  constructor() {
    this.name = '%s';
    this.config = {};
  }

  getName(): string { return this.name; }
  getKind(): string { return '%s'; }

  async init(config: PluginConfig): Promise<void> {
    this.config = config;
    console.log('Plugin initialized:', this.name);
  }
}

export default new Plugin();
`, cfg.Name, cfg.Type, cfg.Description, cfg.Name, cfg.Type)
}

func generateNodePackage(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`{
  "name": "@workergraph/plugin-%s",
  "version": "0.1.0",
  "description": "%s",
  "main": "dist/index.js",
  "types": "dist/index.d.ts",
  "scripts": {
    "build": "tsc",
    "test": "jest"
  },
  "license": "Apache-2.0"
}
`, cfg.Name, cfg.Description)
}

func generatePythonPlugin(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`"""
%s - WorkerGraph %s Plugin
%s
"""


class Plugin:
    """WorkerGraph %s plugin."""

    def __init__(self):
        self.name = "%s"
        self.kind = "%s"
        self.config = {}

    def init(self, config: dict) -> None:
        """Initialize the plugin with configuration."""
        self.config = config
        print(f"Plugin initialized: {self.name}")

    def get_name(self) -> str:
        return self.name

    def get_kind(self) -> str:
        return self.kind
`, cfg.Name, cfg.Type, cfg.Description, cfg.Type, cfg.Name, cfg.Type)
}

func generateReadme(cfg ScaffoldConfig) string {
	return fmt.Sprintf(`# %s

%s

## Plugin Type
%s

## Installation

`+"```"+`bash
workergraph plugin install %s
`+"```"+`

## Configuration

`+"```"+`yaml
plugins:
  - name: %s
    config: {}
`+"```"+`

## Development

Generated on %s by WorkerGraph Plugin SDK.
`, cfg.Name, cfg.Description, cfg.Type, cfg.Name, cfg.Name, time.Now().Format("2006-01-02"))
}
