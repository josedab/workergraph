// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package server provides the main HTTP server that composes all API endpoints and middleware.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/workergraph/workergraph/internal/adapter"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/config"
	"github.com/workergraph/workergraph/internal/metrics"
	"github.com/workergraph/workergraph/internal/normalize"
	wgotel "github.com/workergraph/workergraph/internal/otel"
	"github.com/workergraph/workergraph/internal/slo"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/store/memory"
	pgstore "github.com/workergraph/workergraph/internal/store/postgres"
	"github.com/workergraph/workergraph/internal/store/replay"
)

type registeredAdapter struct {
	adapter  adapter.Adapter
	interval time.Duration
}

// Run is the main entry point for the WorkerGraph server. It orchestrates the
// full application lifecycle: config validation → logger setup → store
// initialization → adapter registration and polling → event bus wiring →
// normalizer goroutine → anomaly detection engine → HTTP server startup.
//
// Run blocks until a SIGINT/SIGTERM signal is received, then performs graceful
// shutdown: the event bus is closed, in-flight HTTP requests are drained (up to
// 10 s), and all background goroutines are cancelled via context.
func Run(cfg *config.Config) error {
	if cfg == nil {
		cfg = config.Default()
	}

	logger := newLogger(cfg.Log)
	slog.SetDefault(logger)

	if strings.EqualFold(cfg.Database.Driver, "postgres") && cfg.Database.DSN == "" {
		logger.Warn("database.driver is set to 'postgres' but no DSN provided; falling back to in-memory store")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var (
		queues           store.QueueStore
		jobs             store.JobStore
		attempts         store.AttemptStore
		workers          store.WorkerStore
		pools            store.WorkerPoolStore
		incidents        store.IncidentStore
		policies         store.PolicyStore
		remediations     store.RemediationStore
		resolutionStates store.ResolutionStateStore
		deployments      store.DeploymentStore
		owners           store.OwnerStore
		audit            store.AuditStore
		graph            store.GraphStore
		slos             store.SLOStore
	)

	if strings.EqualFold(cfg.Database.Driver, "postgres") && cfg.Database.DSN != "" {
		pgStore, err := pgstore.NewStore(cfg.Database.DSN)
		if err != nil {
			return fmt.Errorf("postgres: connect: %w", err)
		}
		defer pgStore.Close()
		if err := pgStore.Migrate(ctx); err != nil {
			return fmt.Errorf("postgres: migrate: %w", err)
		}
		logger.Info("using PostgreSQL store", "dsn", maskDSN(cfg.Database.DSN))
		queues = pgStore.Queues()
		jobs = pgStore.Jobs()
		attempts = pgStore.Attempts()
		workers = pgStore.Workers()
		pools = pgStore.WorkerPools()
		incidents = pgStore.Incidents()
		policies = pgStore.Policies()
		remediations = pgStore.Remediations()
		resolutionStates = pgStore.ResolutionStates()
		deployments = pgStore.Deployments()
		owners = pgStore.Owners()
		audit = pgStore.Audit()
		graph = pgStore.Graph()
		slos = pgStore.SLOs()
	} else {
		memStore := memory.NewStore()
		queues = memStore.Queues()
		jobs = memStore.Jobs()
		attempts = memStore.Attempts()
		workers = memStore.Workers()
		pools = memStore.WorkerPools()
		incidents = memStore.Incidents()
		policies = memStore.Policies()
		remediations = memStore.Remediations()
		resolutionStates = memStore.ResolutionStates()
		deployments = memStore.Deployments()
		owners = memStore.Owners()
		audit = memStore.Audit()
		graph = memStore.Graph()
		slos = memStore.SLOs()
	}

	registry := adapter.NewRegistry()
	eventBus := bus.New(256)
	eventLog := replay.NewEventLog(7 * 24 * time.Hour)
	normalizer := normalize.New(queues, jobs, attempts, workers)
	subscription := eventBus.Subscribe()
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		defer slog.Debug("normalizer goroutine stopped")
		for {
			select {
			case <-gCtx.Done():
				return nil
			case envelope, ok := <-subscription:
				if !ok {
					return nil
				}
				if err := eventLog.Append(envelope); err != nil {
					slog.Error("failed to append event to log", "error", err)
				}
				if err := normalizer.Process(gCtx, envelope); err != nil && !errors.Is(err, context.Canceled) {
					logger.Error("failed to normalize envelope", "event_id", envelope.EventID, "event_type", envelope.EventType, "error", err)
				}
			}
		}
	})

	adapters, err := buildAdapters(cfg, registry)
	if err != nil {
		return err
	}
	for _, candidate := range adapters {
		startPolling(gCtx, candidate.adapter, candidate.interval, eventBus, logger, g)
	}

	engine := buildDetectionEngine(queues, workers, incidents)
	g.Go(func() error {
		if err := engine.Run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("detection engine stopped", "error", err)
		}
		return nil
	})

	metricsStore := metrics.NewMetricsStore(30 * 24 * time.Hour)
	metricsRecorder := metrics.NewRecorder(queues, workers, metricsStore)
	g.Go(func() error {
		if err := metricsRecorder.Run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("metrics recorder stopped", "error", err)
		}
		return nil
	})

	if slos != nil {
		sloComputer := slo.NewComputer(slos, queues)
		g.Go(func() error {
			if err := sloComputer.Run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
				logger.Error("SLO computer stopped", "error", err)
			}
			return nil
		})
	}

	keyStore := auth.NewKeyStore()

	// OTel collector bridge: export metrics/traces and ingest external spans
	otelCfg := wgotel.Config{
		Enabled:     cfg.OpenTelemetry.Enabled,
		Endpoint:    cfg.OpenTelemetry.Endpoint,
		ServiceName: cfg.OpenTelemetry.ServiceName,
		SampleRate:  cfg.OpenTelemetry.SampleRate,
	}
	otelBridge := wgotel.NewCollectorBridge(otelCfg)
	if cfg.OpenTelemetry.Enabled {
		g.Go(func() error {
			if err := otelBridge.Run(gCtx); err != nil && !errors.Is(err, context.Canceled) {
				logger.Error("OTel bridge stopped", "error", err)
			}
			return nil
		})
		logger.Info("OpenTelemetry integration enabled", "endpoint", cfg.OpenTelemetry.Endpoint)
	}

	restHandler := rest.NewHandler(queues, jobs, attempts, workers, pools, incidents, policies, remediations, deployments, owners, audit, graph, registry, eventBus, metricsStore, slos, eventLog)

	remediationEngine, resolutionLoop, err := buildRemediationLoop(cfg, incidents, queues, remediations, audit, restHandler)
	if err != nil {
		return fmt.Errorf("remediation: %w", err)
	}
	if resolutionLoop != nil {
		resolutionLoop.SetStateStore(resolutionStates)
		if err := resolutionLoop.LoadPersistedState(ctx); err != nil {
			logger.Warn("failed to restore persisted resolution loop state", "error", err)
		}
		restHandler.SetResolutionLoop(resolutionLoop, remediationEngine)
		g.Go(func() error {
			return resolutionLoop.Run(gCtx)
		})
		logger.Info("autonomous remediation resolution loop enabled", "dry_run", cfg.Remediation.DryRun, "auto_approve_max_severity", cfg.Remediation.AutoApproveMaxSeverity)
	}

	mux := buildAPIMux(cfg, restHandler, apiDeps{
		queues: queues, jobs: jobs, attempts: attempts, workers: workers,
		pools: pools, incidents: incidents, policies: policies, owners: owners,
	}, eventBus, keyStore, otelBridge)

	httpServer := &http.Server{Addr: cfg.Server.HTTPAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting WorkerGraph server", "addr", cfg.Server.HTTPAddr, "graphql_path", "/graphql", "mcp_path", "/mcp", "adapters", adapterNames(adapters))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		eventBus.Close()
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	eventBus.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	if err := g.Wait(); err != nil {
		return fmt.Errorf("goroutine group: %w", err)
	}
	logger.Info("WorkerGraph server stopped")
	return nil
}
