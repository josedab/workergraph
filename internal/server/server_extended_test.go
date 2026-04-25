package server

import (
	"context"
	"log/slog"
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
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestBuildAdapters_DefaultConfig(t *testing.T) {
	cfg := config.Default()
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		t.Fatalf("buildAdapters failed: %v", err)
	}
	// Default config enables sidekiq, celery, bullmq
	if len(adapters) < 3 {
		t.Errorf("expected at least 3 adapters, got %d", len(adapters))
	}
	names := adapterNames(adapters)
	expected := map[string]bool{"sidekiq": true, "celery": true, "bullmq": true}
	for _, n := range names {
		delete(expected, n)
	}
	if len(expected) > 0 {
		t.Errorf("missing adapters: %v", expected)
	}
}

func TestBuildAdapters_NoAdaptersEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Adapters.Sidekiq.Enabled = false
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		t.Fatalf("buildAdapters failed: %v", err)
	}
	if len(adapters) != 0 {
		t.Errorf("expected 0 adapters, got %d", len(adapters))
	}
}

func TestBuildAdapters_SQSEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Adapters.Sidekiq.Enabled = false
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	cfg.Adapters.SQS.Enabled = true
	cfg.Adapters.SQS.Region = "us-west-2"
	cfg.Adapters.SQS.PollInterval = "10s"
	cfg.Adapters.SQS.WorkspaceID = "test-sqs"
	cfg.Adapters.SQS.DemoMode = true
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		t.Fatalf("buildAdapters failed: %v", err)
	}
	if len(adapters) != 1 {
		t.Fatalf("expected 1 adapter, got %d", len(adapters))
	}
	if adapters[0].adapter.Name() != "sqs" {
		t.Errorf("expected sqs adapter, got %s", adapters[0].adapter.Name())
	}
}

func TestBuildAdapters_InvalidPollInterval(t *testing.T) {
	cfg := config.Default()
	cfg.Adapters.Sidekiq.Enabled = false
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	cfg.Adapters.SQS.Enabled = true
	cfg.Adapters.SQS.PollInterval = "not-a-duration"
	registry := adapter.NewRegistry()
	_, err := buildAdapters(cfg, registry)
	if err == nil {
		t.Fatal("expected error for invalid poll interval")
	}
}

func TestNewLogger(t *testing.T) {
	tests := []struct {
		name   string
		cfg    config.LogConfig
	}{
		{"text format", config.LogConfig{Level: "info", Format: "text"}},
		{"json format", config.LogConfig{Level: "debug", Format: "json"}},
		{"default", config.LogConfig{}},
		{"warn level", config.LogConfig{Level: "warn"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := newLogger(tt.cfg)
			if logger == nil {
				t.Fatal("expected non-nil logger")
			}
		})
	}
}

func TestApplyMiddleware(t *testing.T) {
	var order []string
	mw1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1")
			next.ServeHTTP(w, r)
		})
	}
	mw2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2")
			next.ServeHTTP(w, r)
		})
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusOK)
	})

	wrapped := applyMiddleware(handler, []func(http.Handler) http.Handler{mw1, mw2})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)

	if len(order) != 3 {
		t.Fatalf("expected 3 calls, got %d: %v", len(order), order)
	}
	if order[0] != "mw1" || order[1] != "mw2" || order[2] != "handler" {
		t.Errorf("unexpected order: %v", order)
	}
}

func TestApplyMiddleware_Empty(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	wrapped := applyMiddleware(handler, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestStartPolling(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	eventBus := bus.New(16)
	defer eventBus.Close()
	logger := slog.Default()

	// Create a dummy adapter via the registry
	cfg := config.Default()
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil || len(adapters) == 0 {
		t.Fatalf("need at least one adapter: err=%v, count=%d", err, len(adapters))
	}

	sub := eventBus.Subscribe()
	startPolling(ctx, adapters[0].adapter, 50*time.Millisecond, eventBus, logger, nil)

	// Wait for at least one event
	select {
	case <-sub:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for poll event")
	}
	cancel()
}

func TestRegisterAdapter(t *testing.T) {
	registry := adapter.NewRegistry()
	var registered []registeredAdapter

	err := registerAdapter("sidekiq", "10s", registry, &registered, func(interval time.Duration) adapter.Adapter {
		cfg := config.Default()
		return buildTestSidekiqAdapter(cfg, interval)
	})
	if err != nil {
		t.Fatalf("registerAdapter failed: %v", err)
	}
	if len(registered) != 1 {
		t.Errorf("expected 1 registered adapter, got %d", len(registered))
	}
	if registered[0].interval != 10*time.Second {
		t.Errorf("expected 10s interval, got %v", registered[0].interval)
	}
}

func TestRegisterAdapter_InvalidInterval(t *testing.T) {
	registry := adapter.NewRegistry()
	var registered []registeredAdapter

	err := registerAdapter("test", "bad", registry, &registered, func(interval time.Duration) adapter.Adapter {
		return nil
	})
	if err == nil {
		t.Fatal("expected error for invalid interval")
	}
}

func TestBuildSharedMiddleware_AuthEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Server.Auth.Enabled = true
	ks := auth.NewKeyStore()
	mw := buildSharedMiddleware(cfg, ks)
	if len(mw) < 6 {
		t.Errorf("expected at least 6 middleware with auth enabled, got %d", len(mw))
	}
}

func TestSafeGo_PanicRecovery(t *testing.T) {
	done := make(chan struct{})
	safeGo("test-panic", nil, func() {
		defer close(done)
		panic("test panic")
	})
	select {
	case <-done:
		// Panic was recovered
	case <-time.After(2 * time.Second):
		t.Fatal("safeGo did not recover from panic")
	}
}

func TestSafeGo_WithWaitGroup(t *testing.T) {
	var wg sync.WaitGroup
	executed := false
	safeGo("test-wg", &wg, func() {
		executed = true
	})
	wg.Wait()
	if !executed {
		t.Fatal("safeGo fn was not executed")
	}
}

func TestSafeGo_PanicWithWaitGroup(t *testing.T) {
	var wg sync.WaitGroup
	safeGo("test-wg-panic", &wg, func() {
		panic("wg panic")
	})
	// Should not hang - WaitGroup still decremented after panic
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("WaitGroup not released after panic in safeGo")
	}
}

func TestQueuesEndpoint(t *testing.T) {
	store := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()

	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestIncidentsEndpoint(t *testing.T) {
	store := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()

	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodGet, "/v1/incidents", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestWorkersEndpoint(t *testing.T) {
	store := memory.NewStore()
	eventBus := bus.New(16)
	defer eventBus.Close()

	handler := rest.NewHandler(
		store.Queues(), store.Jobs(), store.Attempts(), store.Workers(),
		store.WorkerPools(), store.Incidents(), store.Policies(),
		store.Remediations(), store.Deployments(), store.Owners(),
		store.Audit(), store.Graph(), adapter.NewRegistry(), eventBus, nil, nil, nil,
	)
	router := rest.NewRouter(handler, rest.RouterConfig{CORSOrigins: []string{"*"}})

	req := httptest.NewRequest(http.MethodGet, "/v1/workers", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

// helper to build a sidekiq adapter using the default config
func buildTestSidekiqAdapter(cfg *config.Config, interval time.Duration) adapter.Adapter {
	registry := adapter.NewRegistry()
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	adapters, _ := buildAdapters(cfg, registry)
	if len(adapters) > 0 {
		return adapters[0].adapter
	}
	return nil
}

func TestBuildAdapters_KafkaEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Adapters.Sidekiq.Enabled = false
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	cfg.Adapters.Kafka.Enabled = true
	cfg.Adapters.Kafka.PollInterval = "10s"
	cfg.Adapters.Kafka.WorkspaceID = "ws-test"
	cfg.Adapters.Kafka.DemoMode = true
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		t.Fatalf("buildAdapters failed: %v", err)
	}
	if len(adapters) != 1 {
		t.Fatalf("expected 1 adapter, got %d", len(adapters))
	}
	if adapters[0].adapter.Name() != "kafka" {
		t.Errorf("expected kafka adapter, got %s", adapters[0].adapter.Name())
	}
}

func TestBuildAdapters_TemporalEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Adapters.Sidekiq.Enabled = false
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	cfg.Adapters.Temporal.Enabled = true
	cfg.Adapters.Temporal.PollInterval = "15s"
	cfg.Adapters.Temporal.WorkspaceID = "ws-test"
	cfg.Adapters.Temporal.DemoMode = true
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		t.Fatalf("buildAdapters failed: %v", err)
	}
	if len(adapters) != 1 {
		t.Fatalf("expected 1 adapter, got %d", len(adapters))
	}
}

func TestStartPolling_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	eventBus := bus.New(16)
	defer eventBus.Close()
	logger := slog.Default()

	cfg := config.Default()
	cfg.Adapters.Celery.Enabled = false
	cfg.Adapters.BullMQ.Enabled = false
	registry := adapter.NewRegistry()
	adapters, err := buildAdapters(cfg, registry)
	if err != nil || len(adapters) == 0 {
		t.Fatalf("need at least one adapter: err=%v", err)
	}

	var wg sync.WaitGroup
	startPolling(ctx, adapters[0].adapter, 50*time.Millisecond, eventBus, logger, &wg)

	cancel()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("startPolling did not stop on context cancel")
	}
}
