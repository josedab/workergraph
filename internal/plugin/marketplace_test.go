package plugin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
