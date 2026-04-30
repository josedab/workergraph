// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// RegistryIndex represents the GitHub-hosted plugin registry index.
type RegistryIndex struct {
	Version  string           `json:"version"`
	Updated  time.Time        `json:"updated"`
	Plugins  []RegistryEntry  `json:"plugins"`
}

// RegistryEntry is a plugin listing in the community registry.
type RegistryEntry struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	Type          string   `json:"type"`
	Description   string   `json:"description"`
	Author        string   `json:"author"`
	Repository    string   `json:"repository"`
	DownloadURL   string   `json:"download_url"`
	Checksum      string   `json:"checksum"`
	Verified      bool     `json:"verified"`
	Downloads     int      `json:"downloads"`
	Compatibility []string `json:"compatibility"`
}

// MarketplaceClient fetches and searches the community plugin registry.
type MarketplaceClient struct {
	registryURL string
	httpClient  *http.Client
	cache       *RegistryIndex
	cacheExpiry time.Time
}

// NewMarketplaceClient creates a client for the plugin marketplace.
func NewMarketplaceClient(registryURL string) *MarketplaceClient {
	if registryURL == "" {
		registryURL = "https://raw.githubusercontent.com/workergraph/plugin-registry/main/index.json"
	}
	return &MarketplaceClient{
		registryURL: registryURL,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

// FetchIndex downloads the plugin registry index.
func (mc *MarketplaceClient) FetchIndex() (*RegistryIndex, error) {
	if mc.cache != nil && time.Now().Before(mc.cacheExpiry) {
		return mc.cache, nil
	}

	resp, err := mc.httpClient.Get(mc.registryURL)
	if err != nil {
		return nil, fmt.Errorf("plugin marketplace: fetch index: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("plugin marketplace: registry returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("plugin marketplace: read body: %w", err)
	}

	var index RegistryIndex
	if err := json.Unmarshal(body, &index); err != nil {
		return nil, fmt.Errorf("plugin marketplace: parse index: %w", err)
	}

	mc.cache = &index
	mc.cacheExpiry = time.Now().Add(5 * time.Minute)
	return &index, nil
}

// Search filters registry entries by type and keyword.
func (mc *MarketplaceClient) Search(pluginType, keyword string) ([]RegistryEntry, error) {
	index, err := mc.FetchIndex()
	if err != nil {
		// Return empty results if registry is unreachable
		return []RegistryEntry{}, nil
	}

	keyword = strings.ToLower(keyword)
	var results []RegistryEntry
	for _, entry := range index.Plugins {
		if pluginType != "" && entry.Type != pluginType {
			continue
		}
		if keyword != "" {
			if !strings.Contains(strings.ToLower(entry.Name), keyword) &&
				!strings.Contains(strings.ToLower(entry.Description), keyword) {
				continue
			}
		}
		results = append(results, entry)
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Downloads > results[j].Downloads
	})
	return results, nil
}

// PluginDir returns the default plugin installation directory.
func PluginDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".workergraph", "plugins")
	}
	return filepath.Join(home, ".workergraph", "plugins")
}

// InstallDir returns the directory for a specific plugin.
func InstallDir(name, version string) string {
	return filepath.Join(PluginDir(), name, version)
}

// IsInstalled checks if a plugin version is installed locally.
func IsInstalled(name, version string) bool {
	dir := InstallDir(name, version)
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

// WriteManifest writes a manifest file to the plugin install directory.
func WriteManifest(manifest *Manifest) error {
	dir := InstallDir(manifest.Name, manifest.Version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("plugin: create dir: %w", err)
	}

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("plugin: marshal manifest: %w", err)
	}

	return os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0o644)
}

// ListInstalled scans the plugin directory and returns installed plugins.
func ListInstalled() ([]*Manifest, error) {
	pluginDir := PluginDir()
	if _, err := os.Stat(pluginDir); os.IsNotExist(err) {
		return []*Manifest{}, nil
	}

	var installed []*Manifest
	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		return nil, fmt.Errorf("plugin: read dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(pluginDir, entry.Name()))
		if err != nil {
			continue
		}
		for _, ver := range versions {
			if !ver.IsDir() {
				continue
			}
			manifestPath := filepath.Join(pluginDir, entry.Name(), ver.Name(), "plugin.json")
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				continue
			}
			var m Manifest
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			installed = append(installed, &m)
		}
	}

	sort.Slice(installed, func(i, j int) bool {
		return installed[i].Name < installed[j].Name
	})
	return installed, nil
}

// Uninstall removes a plugin from the local installation.
func Uninstall(name, version string) error {
	dir := InstallDir(name, version)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return fmt.Errorf("plugin %s@%s not installed", name, version)
	}
	return os.RemoveAll(dir)
}

// SubmissionRequest represents a community plugin submission.
type SubmissionRequest struct {
	Manifest    Manifest `json:"manifest"`
	Repository  string   `json:"repository"`
	Description string   `json:"description"`
	AuthorEmail string   `json:"author_email"`
	License     string   `json:"license"`
}

// SubmissionStatus represents the review status of a submission.
type SubmissionStatus struct {
	ID          string    `json:"id"`
	PluginName  string    `json:"plugin_name"`
	Version     string    `json:"version"`
	Status      string    `json:"status"` // pending, approved, rejected
	SubmittedAt time.Time `json:"submitted_at"`
	ReviewedAt  time.Time `json:"reviewed_at,omitempty"`
	Feedback    string    `json:"feedback,omitempty"`
}

// VersionCompatibility checks if a plugin is compatible with the current WorkerGraph version.
func VersionCompatibility(manifest *Manifest, currentVersion string) bool {
	if manifest.MinVersion == "" {
		return true
	}
	return compareVersions(currentVersion, manifest.MinVersion) >= 0
}

// compareVersions returns -1 if a < b, 0 if equal, 1 if a > b.
func compareVersions(a, b string) int {
	aParts := splitVersion(a)
	bParts := splitVersion(b)
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		if aParts[i] < bParts[i] {
			return -1
		}
		if aParts[i] > bParts[i] {
			return 1
		}
	}
	if len(aParts) < len(bParts) {
		return -1
	}
	if len(aParts) > len(bParts) {
		return 1
	}
	return 0
}

func splitVersion(v string) []int {
	v = strings.TrimPrefix(v, "v")
	parts := strings.Split(v, ".")
	result := make([]int, len(parts))
	for i, p := range parts {
		var n int
		fmt.Sscanf(p, "%d", &n)
		result[i] = n
	}
	return result
}

// SDKInfo describes the plugin SDK for a given language.
type SDKInfo struct {
	Language   string   `json:"language"`
	Package    string   `json:"package"`
	Version    string   `json:"version"`
	Interfaces []string `json:"interfaces"`
	DocsURL    string   `json:"docs_url"`
}

// GetSDKInfos returns SDK information for all supported languages.
func GetSDKInfos() []SDKInfo {
	return []SDKInfo{
		{Language: "go", Package: "github.com/workergraph/workergraph/pkg/sdk", Version: "1.0.0",
			Interfaces: []string{"Adapter", "Detector", "Notifier", "PlaybookAction"},
			DocsURL:    "https://docs.workergraph.dev/sdk/go"},
		{Language: "node", Package: "@workergraph/sdk", Version: "1.0.0",
			Interfaces: []string{"Adapter", "Detector", "Notifier"},
			DocsURL:    "https://docs.workergraph.dev/sdk/node"},
		{Language: "python", Package: "workergraph-sdk", Version: "1.0.0",
			Interfaces: []string{"Adapter", "Detector", "Notifier"},
			DocsURL:    "https://docs.workergraph.dev/sdk/python"},
	}
}

// PluginDocTemplate returns a documentation template for a new plugin.
func PluginDocTemplate(manifest *Manifest) string {
	return fmt.Sprintf(`# %s

> %s

## Installation

`+"```"+`bash
wg plugin install %s@%s
`+"```"+`

## Configuration

Add to your `+"`workergraph.yaml`"+`:

`+"```"+`yaml
# Configuration example for %s
`+"```"+`

## Author

%s

## License

%s
`, manifest.Name, manifest.Description, manifest.Name, manifest.Version,
		manifest.Name, manifest.Author, manifest.License)
}
