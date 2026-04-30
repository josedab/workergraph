// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"io"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/plugin"
)

// validPluginParam prevents path traversal in plugin name/version URL params.
var validPluginParam = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// ListPlugins handles GET /v1/plugins. Returns all installed plugins.
func (h *Handler) ListPlugins(w http.ResponseWriter, r *http.Request) {
	pluginType := plugin.PluginType(r.URL.Query().Get("type"))
	keyword := r.URL.Query().Get("q")
	if pluginType != "" || keyword != "" {
		results := h.pluginRegistry.Search(pluginType, keyword)
		writeJSON(w, http.StatusOK, map[string]any{"data": results})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.pluginRegistry.List()})
}

// GetPlugin handles GET /v1/plugins/{name}/{version}.
func (h *Handler) GetPlugin(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	version := chi.URLParam(r, "version")
	if name == "" || version == "" {
		writeError(w, http.StatusBadRequest, "name and version are required")
		return
	}
	if !validPluginParam.MatchString(name) || !validPluginParam.MatchString(version) {
		writeError(w, http.StatusBadRequest, "invalid plugin name or version")
		return
	}
	manifest, err := h.pluginRegistry.Get(name, version)
	if err != nil {
		writeError(w, http.StatusNotFound, "plugin not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": manifest})
}

// InstallPlugin handles POST /v1/plugins. Installs a plugin from its manifest.
func (h *Handler) InstallPlugin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // 10MB limit
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}

	manifest, err := plugin.ParseManifest(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid plugin manifest")
		return
	}

	if err := h.pluginRegistry.Install(manifest, nil); err != nil {
		slog.Error("plugin install failed", "error", err)
		writeError(w, http.StatusConflict, "plugin installation failed")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"data": manifest, "status": "installed"})
}

// RemovePlugin handles DELETE /v1/plugins/{name}/{version}.
func (h *Handler) RemovePlugin(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	version := chi.URLParam(r, "version")
	if name == "" || version == "" {
		writeError(w, http.StatusBadRequest, "name and version are required")
		return
	}
	if !validPluginParam.MatchString(name) || !validPluginParam.MatchString(version) {
		writeError(w, http.StatusBadRequest, "invalid plugin name or version")
		return
	}
	if err := h.pluginRegistry.Remove(name, version); err != nil {
		writeError(w, http.StatusNotFound, "plugin not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "removed"})
}

// SearchMarketplace handles GET /v1/marketplace/plugins. Searches the community registry.
func (h *Handler) SearchMarketplace(w http.ResponseWriter, r *http.Request) {
	pluginType := r.URL.Query().Get("type")
	keyword := r.URL.Query().Get("q")

	results, err := h.marketplaceClient.Search(pluginType, keyword)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "marketplace unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": results})
}

// PluginSDKInfo handles GET /v1/plugins/sdk-info. Returns SDK development info.
func (h *Handler) PluginSDKInfo(w http.ResponseWriter, r *http.Request) {
	sdkInfo := map[string]any{
		"plugin_types": []string{"adapter", "detector", "notifier", "playbook"},
		"manifest_schema": map[string]string{
			"name":        "string (required)",
			"version":     "string (required, semver)",
			"type":        "string (required: adapter|detector|notifier|playbook)",
			"description": "string",
			"author":      "string (required)",
			"license":     "string",
			"repository":  "string (git URL)",
			"min_version": "string (minimum WorkerGraph version)",
			"checksum":    "string (SHA256 of plugin binary)",
		},
		"sdks": map[string]any{
			"go":     map[string]string{"package": "github.com/workergraph/workergraph/pkg/sdk", "docs": "https://docs.workergraph.dev/sdk/go"},
			"node":   map[string]string{"package": "@workergraph/sdk", "docs": "https://docs.workergraph.dev/sdk/node"},
			"python": map[string]string{"package": "workergraph-sdk", "docs": "https://docs.workergraph.dev/sdk/python"},
			"ruby":   map[string]string{"package": "workergraph-sdk", "docs": "https://docs.workergraph.dev/sdk/ruby"},
		},
		"interfaces": map[string]string{
			"adapter":  "Adapter interface: Name(), Kind(), Poll(), Stream(), Health()",
			"detector": "Detector interface: Name(), Detect(ctx, snapshot)",
			"notifier": "Notifier interface: Name(), Send(ctx, notification)",
			"playbook": "ActionExecutor: func(ctx, action) (string, error)",
		},
		"registry_url": "https://github.com/workergraph/plugin-registry",
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": sdkInfo})
}
