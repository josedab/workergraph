// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/plugin"
)

func newChiContext(params map[string]string) context.Context {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return context.WithValue(context.Background(), chi.RouteCtxKey, rctx)
}

func newPluginHandler() *Handler {
	return &Handler{
		pluginRegistry:    plugin.NewRegistry(),
		marketplaceClient: plugin.NewMarketplaceClient(""),
	}
}

func TestListPlugins_Empty(t *testing.T) {
	h := newPluginHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/plugins", nil)
	rr := httptest.NewRecorder()
	h.ListPlugins(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"data"`) {
		t.Error("expected data field in response")
	}
}

func TestInstallPlugin_ValidManifest(t *testing.T) {
	h := newPluginHandler()
	manifest := `
name: test-adapter
version: "1.0.0"
type: adapter
description: A test adapter
author: tester
`
	req := httptest.NewRequest(http.MethodPost, "/v1/plugins", strings.NewReader(manifest))
	rr := httptest.NewRecorder()
	h.InstallPlugin(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestInstallPlugin_InvalidManifest(t *testing.T) {
	h := newPluginHandler()
	req := httptest.NewRequest(http.MethodPost, "/v1/plugins", strings.NewReader("not yaml: ["))
	rr := httptest.NewRecorder()
	h.InstallPlugin(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestInstallPlugin_MissingRequiredFields(t *testing.T) {
	h := newPluginHandler()
	manifest := `
name: ""
version: "1.0.0"
`
	req := httptest.NewRequest(http.MethodPost, "/v1/plugins", strings.NewReader(manifest))
	rr := httptest.NewRecorder()
	h.InstallPlugin(rr, req)

	// Should fail validation for missing name/type/author
	if rr.Code == http.StatusCreated {
		t.Fatal("expected error for incomplete manifest")
	}
}

func TestGetPlugin_NotFound(t *testing.T) {
	h := newPluginHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/plugins/nonexistent/1.0.0", nil)
	rr := httptest.NewRecorder()

	// Need chi context for URL params
	chiCtx := newChiContext(map[string]string{"name": "nonexistent", "version": "1.0.0"})
	req = req.WithContext(chiCtx)

	h.GetPlugin(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestPluginSDKInfo(t *testing.T) {
	h := newPluginHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/plugins/sdk-info", nil)
	rr := httptest.NewRecorder()
	h.PluginSDKInfo(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "plugin_types") {
		t.Error("expected plugin_types in SDK info")
	}
	if !strings.Contains(body, "manifest_schema") {
		t.Error("expected manifest_schema in SDK info")
	}
}

func TestListPlugins_Search(t *testing.T) {
	h := newPluginHandler()
	// Install a test plugin first
	manifest := &plugin.Manifest{
		Name:    "search-test-plugin",
		Version: "1.0.0",
		Type:    plugin.PluginTypeDetector,
		Author:  "tester",
	}
	h.pluginRegistry.Install(manifest, nil)

	req := httptest.NewRequest(http.MethodGet, "/v1/plugins?type=detector", nil)
	rr := httptest.NewRecorder()
	h.ListPlugins(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "search-test-plugin") {
		t.Error("expected search-test-plugin in results")
	}
}
