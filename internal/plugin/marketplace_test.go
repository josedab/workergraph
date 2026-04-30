// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewMarketplaceClient_Defaults(t *testing.T) {
	mc := NewMarketplaceClient("")
	if mc.registryURL == "" {
		t.Fatal("expected default registry URL")
	}
	if mc.httpClient == nil {
		t.Fatal("expected non-nil http client")
	}
}

func TestNewMarketplaceClient_CustomURL(t *testing.T) {
	mc := NewMarketplaceClient("https://custom.registry.com/index.json")
	if mc.registryURL != "https://custom.registry.com/index.json" {
		t.Fatalf("got %s", mc.registryURL)
	}
}

func TestFetchIndex(t *testing.T) {
	index := RegistryIndex{
		Version: "1.0",
		Plugins: []RegistryEntry{
			{Name: "plugin-a", Type: "adapter", Description: "Test A", Downloads: 100},
			{Name: "plugin-b", Type: "detector", Description: "Test B", Downloads: 50},
		},
	}

	t.Run("valid JSON response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(index)
		}))
		defer srv.Close()

		mc := NewMarketplaceClient(srv.URL)
		got, err := mc.FetchIndex()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got.Plugins) != 2 {
			t.Fatalf("got %d plugins, want 2", len(got.Plugins))
		}
	})

	t.Run("caching returns same result", func(t *testing.T) {
		callCount := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			callCount++
			json.NewEncoder(w).Encode(index)
		}))
		defer srv.Close()

		mc := NewMarketplaceClient(srv.URL)
		mc.FetchIndex()
		mc.FetchIndex()
		if callCount != 1 {
			t.Fatalf("expected 1 HTTP call (cached), got %d", callCount)
		}
	})

	t.Run("non-200 status returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		mc := NewMarketplaceClient(srv.URL)
		_, err := mc.FetchIndex()
		if err == nil {
			t.Fatal("expected error for non-200")
		}
	})

	t.Run("invalid JSON returns error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("not json"))
		}))
		defer srv.Close()

		mc := NewMarketplaceClient(srv.URL)
		_, err := mc.FetchIndex()
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})
}

func TestSearch(t *testing.T) {
	index := RegistryIndex{
		Plugins: []RegistryEntry{
			{Name: "rabbitmq-adapter", Type: "adapter", Description: "RabbitMQ", Downloads: 200},
			{Name: "custom-detector", Type: "detector", Description: "Custom", Downloads: 50},
			{Name: "sqs-adapter", Type: "adapter", Description: "SQS queue", Downloads: 150},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(index)
	}))
	defer srv.Close()

	mc := NewMarketplaceClient(srv.URL)

	t.Run("filter by type", func(t *testing.T) {
		results, err := mc.Search("adapter", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 2 {
			t.Fatalf("got %d, want 2", len(results))
		}
	})

	t.Run("filter by keyword", func(t *testing.T) {
		results, err := mc.Search("", "rabbit")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 || results[0].Name != "rabbitmq-adapter" {
			t.Fatalf("unexpected results: %+v", results)
		}
	})

	t.Run("sorted by downloads", func(t *testing.T) {
		results, err := mc.Search("adapter", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if results[0].Downloads < results[1].Downloads {
			t.Error("results not sorted by downloads desc")
		}
	})

	t.Run("no matches", func(t *testing.T) {
		results, err := mc.Search("webhook", "nonexistent")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 0 {
			t.Fatalf("got %d, want 0", len(results))
		}
	})
}

func TestInstallDir(t *testing.T) {
	dir := InstallDir("my-plugin", "1.2.3")
	if !filepath.IsAbs(dir) && dir == "" {
		t.Fatal("expected non-empty path")
	}
	if filepath.Base(dir) != "1.2.3" {
		t.Errorf("expected version dir, got %s", filepath.Base(dir))
	}
}

func TestWriteManifestAndUninstall(t *testing.T) {
	// Use a temp dir to avoid polluting the real plugin directory
	tmpDir := t.TempDir()
	origPluginDir := PluginDir
	// We can't easily override PluginDir since it's a func, so we test
	// the JSON marshaling portion at least
	_ = origPluginDir

	manifest := &Manifest{
		Name:    "test-plugin",
		Version: "0.1.0",
		Type:    PluginTypeAdapter,
		Author:  "test",
	}

	// Test manual write to temp dir
	dir := filepath.Join(tmpDir, manifest.Name, manifest.Version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Verify the file was written
	read, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var got Manifest
	if err := json.Unmarshal(read, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "test-plugin" {
		t.Errorf("name = %s, want test-plugin", got.Name)
	}
}

func TestUninstall_NotInstalled(t *testing.T) {
	err := Uninstall("nonexistent-plugin", "9.9.9")
	if err == nil {
		t.Fatal("expected error for uninstalling non-existent plugin")
	}
}

func TestVersionCompatibility(t *testing.T) {
	tests := []struct {
		name           string
		minVersion     string
		currentVersion string
		want           bool
	}{
		{"no min version", "", "1.0.0", true},
		{"exact match", "1.0.0", "1.0.0", true},
		{"current higher", "1.0.0", "2.0.0", true},
		{"current lower", "2.0.0", "1.0.0", false},
		{"patch higher", "1.0.0", "1.0.1", true},
		{"minor higher", "1.0.0", "1.1.0", true},
		{"with v prefix", "v1.0.0", "v1.0.0", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := &Manifest{MinVersion: tt.minVersion}
			got := VersionCompatibility(m, tt.currentVersion)
			if got != tt.want {
				t.Errorf("VersionCompatibility(%q, %q) = %v, want %v", tt.minVersion, tt.currentVersion, got, tt.want)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "2.0.0", -1},
		{"2.0.0", "1.0.0", 1},
		{"1.1.0", "1.0.0", 1},
		{"1.0.1", "1.0.0", 1},
		{"1.0", "1.0.0", -1},
		{"v1.0.0", "1.0.0", 0},
	}
	for _, tt := range tests {
		t.Run(tt.a+"_vs_"+tt.b, func(t *testing.T) {
			t.Parallel()
			got := compareVersions(tt.a, tt.b)
			if got != tt.want {
				t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestGetSDKInfos(t *testing.T) {
	infos := GetSDKInfos()
	if len(infos) != 3 {
		t.Fatalf("expected 3 SDKs, got %d", len(infos))
	}

	languages := map[string]bool{}
	for _, info := range infos {
		languages[info.Language] = true
		if info.Package == "" {
			t.Errorf("SDK for %s has empty package", info.Language)
		}
		if info.Version == "" {
			t.Errorf("SDK for %s has empty version", info.Language)
		}
		if len(info.Interfaces) == 0 {
			t.Errorf("SDK for %s has no interfaces", info.Language)
		}
		if info.DocsURL == "" {
			t.Errorf("SDK for %s has empty docs URL", info.Language)
		}
	}

	for _, lang := range []string{"go", "node", "python"} {
		if !languages[lang] {
			t.Errorf("missing SDK for %s", lang)
		}
	}
}

func TestPluginDocTemplate(t *testing.T) {
	manifest := &Manifest{
		Name:        "my-plugin",
		Version:     "1.0.0",
		Description: "A test plugin",
		Author:      "Test Author",
		License:     "MIT",
	}
	doc := PluginDocTemplate(manifest)
	if doc == "" {
		t.Fatal("expected non-empty template")
	}
	if !strings.Contains(doc, "my-plugin") {
		t.Error("template should contain plugin name")
	}
	if !strings.Contains(doc, "1.0.0") {
		t.Error("template should contain version")
	}
	if !strings.Contains(doc, "Test Author") {
		t.Error("template should contain author")
	}
	if !strings.Contains(doc, "MIT") {
		t.Error("template should contain license")
	}
}

func TestSearch_DescriptionKeyword(t *testing.T) {
	index := RegistryIndex{
		Plugins: []RegistryEntry{
			{Name: "queue-monitor", Type: "detector", Description: "Monitors Redis queues"},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(index)
	}))
	defer srv.Close()

	mc := NewMarketplaceClient(srv.URL)
	results, err := mc.Search("", "redis")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result for 'redis' keyword, got %d", len(results))
	}
}

func TestPluginDir(t *testing.T) {
	dir := PluginDir()
	if dir == "" {
		t.Fatal("expected non-empty plugin dir")
	}
}

func TestIsInstalled_NotInstalled(t *testing.T) {
	if IsInstalled("nonexistent-plugin", "99.99.99") {
		t.Fatal("expected not installed for nonexistent plugin")
	}
}

func TestIsInstalled_Exists(t *testing.T) {
	dir := InstallDir("test-plugin-exists", "1.0.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Join(PluginDir(), "test-plugin-exists"))

	if !IsInstalled("test-plugin-exists", "1.0.0") {
		t.Error("plugin should be detected as installed")
	}
}

func TestListInstalled_Empty(t *testing.T) {
	// Use a temp dir to avoid interference
	origHome := os.Getenv("HOME")
	tmpDir := t.TempDir()
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	installed, err := ListInstalled()
	if err != nil {
		t.Fatalf("ListInstalled: %v", err)
	}
	if len(installed) != 0 {
		t.Errorf("expected empty list, got %d", len(installed))
	}
}

func TestListInstalled_MultiplePlugins(t *testing.T) {
	origHome := os.Getenv("HOME")
	tmpDir := t.TempDir()
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	manifests := []*Manifest{
		{Name: "alpha-plugin", Version: "1.0.0", Type: PluginTypeAdapter, Description: "Alpha"},
		{Name: "beta-plugin", Version: "2.0.0", Type: PluginTypeDetector, Description: "Beta"},
	}
	for _, m := range manifests {
		if err := WriteManifest(m); err != nil {
			t.Fatalf("WriteManifest: %v", err)
		}
	}

	installed, err := ListInstalled()
	if err != nil {
		t.Fatalf("ListInstalled: %v", err)
	}
	if len(installed) != 2 {
		t.Fatalf("expected 2 installed, got %d", len(installed))
	}
	// Should be sorted by name
	if installed[0].Name != "alpha-plugin" {
		t.Errorf("first plugin = %s, want alpha-plugin", installed[0].Name)
	}
}

func TestSplitVersion_VPrefix(t *testing.T) {
	parts := splitVersion("v1.2.3")
	if len(parts) != 3 || parts[0] != 1 || parts[1] != 2 || parts[2] != 3 {
		t.Errorf("splitVersion(v1.2.3) = %v, want [1,2,3]", parts)
	}
}

func TestSplitVersion_NoPrefix(t *testing.T) {
	parts := splitVersion("2.0.0")
	if len(parts) != 3 || parts[0] != 2 || parts[1] != 0 || parts[2] != 0 {
		t.Errorf("splitVersion(2.0.0) = %v, want [2,0,0]", parts)
	}
}

func TestCompareVersions_Equal(t *testing.T) {
	if compareVersions("1.2.3", "1.2.3") != 0 {
		t.Error("equal versions should return 0")
	}
}

func TestCompareVersions_LessThan(t *testing.T) {
	if compareVersions("1.0.0", "2.0.0") != -1 {
		t.Error("1.0.0 < 2.0.0 should return -1")
	}
	if compareVersions("1.2.3", "1.2.4") != -1 {
		t.Error("1.2.3 < 1.2.4 should return -1")
	}
}

func TestVersionCompatibility_Compatible(t *testing.T) {
	m := &Manifest{MinVersion: "1.0.0"}
	if !VersionCompatibility(m, "1.5.0") {
		t.Error("1.5.0 should be compatible with min 1.0.0")
	}
}

func TestVersionCompatibility_Incompatible(t *testing.T) {
	m := &Manifest{MinVersion: "2.0.0"}
	if VersionCompatibility(m, "1.5.0") {
		t.Error("1.5.0 should NOT be compatible with min 2.0.0")
	}
}

func TestVersionCompatibility_NoMinVersion(t *testing.T) {
	m := &Manifest{MinVersion: ""}
	if !VersionCompatibility(m, "1.0.0") {
		t.Error("no min version means always compatible")
	}
}

func TestGetSDKInfos_AllLanguages(t *testing.T) {
	sdks := GetSDKInfos()
	if len(sdks) != 3 {
		t.Fatalf("expected 3 SDKs, got %d", len(sdks))
	}
	languages := map[string]bool{}
	for _, s := range sdks {
		languages[s.Language] = true
		if s.Package == "" {
			t.Errorf("SDK %s has empty package", s.Language)
		}
		if len(s.Interfaces) == 0 {
			t.Errorf("SDK %s has no interfaces", s.Language)
		}
	}
	for _, lang := range []string{"go", "node", "python"} {
		if !languages[lang] {
			t.Errorf("missing SDK for %s", lang)
		}
	}
}
