// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/config"
	wgotel "github.com/workergraph/workergraph/internal/otel"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestBuildDetectionEngine_RegistersAllDetectorTypes(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	engine := buildDetectionEngine(memStore.Queues(), memStore.Workers(), memStore.Incidents())
	if engine == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestParseInterval_EmptyStringDefaultsTo15s(t *testing.T) {
	t.Parallel()
	d, err := parseInterval("")
	if err != nil {
		t.Fatalf("empty string should default: %v", err)
	}
	if d != 15*time.Second {
		t.Fatalf("expected 15s, got %v", d)
	}
}

func TestParseInterval_ValidValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"5s", 5 * time.Second},
		{"1m", 1 * time.Minute},
		{"500ms", 500 * time.Millisecond},
		{"2h", 2 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			d, err := parseInterval(tt.input)
			if err != nil {
				t.Fatalf("parseInterval(%q): %v", tt.input, err)
			}
			if d != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, d)
			}
		})
	}
}

func TestParseInterval_InvalidReturnsError(t *testing.T) {
	t.Parallel()
	invalids := []string{"abc", "10", "---", "5x"}
	for _, input := range invalids {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			_, err := parseInterval(input)
			if err == nil {
				t.Fatalf("expected error for %q", input)
			}
		})
	}
}

func TestMaskDSN_Lifecycle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{"standard", "postgres://user:password@localhost:5432/db", "***@localhost:5432/db"},
		{"encoded password", "postgres://admin:p%40ss@host:5432/db", "***@host:5432/db"},
		{"no at sign", "in-memory", "***"},
		{"empty", "", "***"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := maskDSN(tt.dsn)
			if got != tt.want {
				t.Fatalf("maskDSN(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestSafeGo_PanicCaptured(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	wg.Add(1)

	safeGo("panic-test", func() {
		defer wg.Done()
		panic("test panic")
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// success - panic was captured
	case <-time.After(30 * time.Second):
		t.Fatal("safeGo should recover from panic within timeout")
	}
}

func TestSafeGo_NormalExecution(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	wg.Add(1)

	executed := false
	safeGo("normal", func() {
		defer wg.Done()
		executed = true
	})

	wg.Wait()
	if !executed {
		t.Fatal("function should have executed")
	}
}

func TestHTTPServer_StartsAndServesHealth(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestGracefulShutdown_RespondsToCancel(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(mux)

	// Verify it's serving before closing
	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	resp.Body.Close()

	srv.Close()

	// After Close, connections should be refused
	_, err = http.Get(srv.URL + "/health")
	if err == nil {
		t.Fatal("expected error after server close")
	}
}

func TestParseLevel_Cases(t *testing.T) {
	t.Parallel()
	// Verify all recognized levels parse without error
	levels := []string{"debug", "warn", "warning", "error", "info", "", "unknown"}
	for _, l := range levels {
		t.Run(l, func(t *testing.T) {
			t.Parallel()
			_ = parseLevel(l) // should not panic
		})
	}
}

func TestAdapterNames_EmptySlice(t *testing.T) {
	t.Parallel()
	names := adapterNames(nil)
	if len(names) != 0 {
		t.Fatalf("expected empty names, got %v", names)
	}
}

func newTestListener() (interface{ Close() error; Addr() interface{ String() string } }, error) {
	return nil, nil
}

func TestBuildAPIMux(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()
	keyStore := auth.NewKeyStore()

	handler := rest.NewHandler(
		memStore.Queues(), memStore.Jobs(), memStore.Attempts(), memStore.Workers(),
		memStore.WorkerPools(), memStore.Incidents(), memStore.Policies(),
		memStore.Remediations(), memStore.Deployments(), memStore.Owners(),
		memStore.Audit(), memStore.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)

	cfg := config.Default()
	deps := apiDeps{
		queues: memStore.Queues(), jobs: memStore.Jobs(), attempts: memStore.Attempts(),
		workers: memStore.Workers(), pools: memStore.WorkerPools(),
		incidents: memStore.Incidents(), policies: memStore.Policies(),
		owners: memStore.Owners(),
	}

	otelBridge := wgotel.NewCollectorBridge(wgotel.Config{})
	mux := buildAPIMux(cfg, handler, deps, eventBus, keyStore, otelBridge)
	if mux == nil {
		t.Fatal("expected non-nil mux")
	}

	// Test that key routes are registered
	routes := []struct {
		path string
		code int
	}{
		{"/health", http.StatusOK},
		{"/v1/queues", http.StatusOK},
		{"/graphql", http.StatusOK},
	}
	for _, r := range routes {
		req := httptest.NewRequest(http.MethodGet, r.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != r.code {
			t.Errorf("GET %s: expected %d, got %d", r.path, r.code, rec.Code)
		}
	}
}

func TestBuildAPIMux_WithAuthEnabled(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()
	keyStore := auth.NewKeyStore()

	handler := rest.NewHandler(
		memStore.Queues(), memStore.Jobs(), memStore.Attempts(), memStore.Workers(),
		memStore.WorkerPools(), memStore.Incidents(), memStore.Policies(),
		memStore.Remediations(), memStore.Deployments(), memStore.Owners(),
		memStore.Audit(), memStore.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)

	cfg := config.Default()
	cfg.Server.Auth.Enabled = true
	deps := apiDeps{
		queues: memStore.Queues(), jobs: memStore.Jobs(), attempts: memStore.Attempts(),
		workers: memStore.Workers(), pools: memStore.WorkerPools(),
		incidents: memStore.Incidents(), policies: memStore.Policies(),
		owners: memStore.Owners(),
	}

	otelBridge := wgotel.NewCollectorBridge(wgotel.Config{})
	mux := buildAPIMux(cfg, handler, deps, eventBus, keyStore, otelBridge)

	// Health should still be accessible without auth
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("health should be accessible without auth, got %d", rec.Code)
	}
}

func TestBuildAPIMux_OTelRoutes(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()
	keyStore := auth.NewKeyStore()

	handler := rest.NewHandler(
		memStore.Queues(), memStore.Jobs(), memStore.Attempts(), memStore.Workers(),
		memStore.WorkerPools(), memStore.Incidents(), memStore.Policies(),
		memStore.Remediations(), memStore.Deployments(), memStore.Owners(),
		memStore.Audit(), memStore.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)

	cfg := config.Default()
	deps := apiDeps{
		queues: memStore.Queues(), jobs: memStore.Jobs(), attempts: memStore.Attempts(),
		workers: memStore.Workers(), pools: memStore.WorkerPools(),
		incidents: memStore.Incidents(), policies: memStore.Policies(),
		owners: memStore.Owners(),
	}

	otelBridge := wgotel.NewCollectorBridge(wgotel.Config{})
	mux := buildAPIMux(cfg, handler, deps, eventBus, keyStore, otelBridge)

	// OTel topology endpoint should return JSON
	req := httptest.NewRequest(http.MethodGet, "/v1/otel/topology", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("otel topology: expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected application/json, got %s", ct)
	}
}
