// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"testing"
)

var testManifestYAML = `
name: workergraph-rabbitmq
version: "1.0.0"
type: adapter
description: RabbitMQ adapter for WorkerGraph
author: community
license: Apache-2.0
repository: github.com/example/workergraph-rabbitmq
min_version: "1.0"
compatibility:
  - "1.x"
  - "2.x"
`

func TestParseManifest(t *testing.T) {
	m, err := ParseManifest([]byte(testManifestYAML))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if m.Name != "workergraph-rabbitmq" {
		t.Errorf("expected workergraph-rabbitmq, got %s", m.Name)
	}
	if m.Type != PluginTypeAdapter {
		t.Errorf("expected adapter type, got %s", m.Type)
	}
	if len(m.Compatibility) != 2 {
		t.Errorf("expected 2 compatibility entries, got %d", len(m.Compatibility))
	}
}

func TestManifest_Validate(t *testing.T) {
	m, _ := ParseManifest([]byte(testManifestYAML))
	if err := m.Validate(); err != nil {
		t.Errorf("expected valid manifest: %v", err)
	}

	bad := &Manifest{}
	if err := bad.Validate(); err == nil {
		t.Error("expected validation error for empty manifest")
	}

	badType := &Manifest{Name: "test", Version: "1.0", Type: "invalid", Author: "test"}
	if err := badType.Validate(); err == nil {
		t.Error("expected validation error for invalid type")
	}
}

func TestRegistry_InstallListRemove(t *testing.T) {
	reg := NewRegistry()
	m, _ := ParseManifest([]byte(testManifestYAML))

	if err := reg.Install(m, nil); err != nil {
		t.Fatalf("install failed: %v", err)
	}

	// Duplicate install
	if err := reg.Install(m, nil); err == nil {
		t.Error("expected error for duplicate install")
	}

	plugins := reg.List()
	if len(plugins) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(plugins))
	}

	got, err := reg.Get("workergraph-rabbitmq", "1.0.0")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if got.Author != "community" {
		t.Errorf("expected community, got %s", got.Author)
	}

	if err := reg.Remove("workergraph-rabbitmq", "1.0.0"); err != nil {
		t.Fatalf("remove failed: %v", err)
	}

	plugins = reg.List()
	if len(plugins) != 0 {
		t.Errorf("expected 0 plugins after remove, got %d", len(plugins))
	}
}

func TestRegistry_Search(t *testing.T) {
	reg := NewRegistry()
	reg.Install(&Manifest{Name: "rabbitmq-adapter", Version: "1.0", Type: PluginTypeAdapter, Author: "test", Description: "RabbitMQ support"}, nil)
	reg.Install(&Manifest{Name: "custom-detector", Version: "1.0", Type: PluginTypeDetector, Author: "test", Description: "Custom detector"}, nil)

	adapters := reg.Search(PluginTypeAdapter, "")
	if len(adapters) != 1 {
		t.Errorf("expected 1 adapter, got %d", len(adapters))
	}

	byKeyword := reg.Search("", "rabbit")
	if len(byKeyword) != 1 {
		t.Errorf("expected 1 result for 'rabbit', got %d", len(byKeyword))
	}
}

func TestChecksum(t *testing.T) {
	data := []byte("test plugin binary data")
	checksum := ComputeChecksum(data)
	if !VerifyChecksum(data, checksum) {
		t.Error("checksum verification should pass")
	}
	if VerifyChecksum(data, "invalid") {
		t.Error("checksum verification should fail for wrong checksum")
	}
}

func TestRegistry_ChecksumVerification(t *testing.T) {
	reg := NewRegistry()
	data := []byte("plugin binary")
	correctChecksum := ComputeChecksum(data)

	m := &Manifest{Name: "verified-plugin", Version: "1.0", Type: PluginTypeAdapter, Author: "test", Checksum: correctChecksum}
	if err := reg.Install(m, data); err != nil {
		t.Fatalf("install with correct checksum failed: %v", err)
	}

	m2 := &Manifest{Name: "bad-plugin", Version: "1.0", Type: PluginTypeAdapter, Author: "test", Checksum: "wrong"}
	if err := reg.Install(m2, data); err == nil {
		t.Error("expected error for wrong checksum")
	}
}
