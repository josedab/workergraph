// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package bootstrap provides application lifecycle management for the
// WorkerGraph server. It extracts initialization, startup, and shutdown
// logic from the monolithic Run() function into composable stages.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/config"
	"github.com/workergraph/workergraph/internal/metrics"
	"github.com/workergraph/workergraph/internal/normalize"
	wgotel "github.com/workergraph/workergraph/internal/otel"
	"github.com/workergraph/workergraph/internal/slo"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/store/memory"
	"github.com/workergraph/workergraph/internal/store/replay"
	pgstore "github.com/workergraph/workergraph/internal/store/postgres"
)

// Stores groups all store interfaces used by the application.
type Stores struct {
	Queues       store.QueueStore
	Jobs         store.JobStore
	Attempts     store.AttemptStore
	Workers      store.WorkerStore
	Pools        store.WorkerPoolStore
	Incidents    store.IncidentStore
	Policies     store.PolicyStore
	Remediations store.RemediationStore
	Deployments  store.DeploymentStore
	Owners       store.OwnerStore
	Audit        store.AuditStore
	Graph        store.GraphStore
	SLOs         store.SLOStore
}

// App holds all initialized components of the WorkerGraph server.
type App struct {
	Config       *config.Config
	Logger       *slog.Logger
	Stores       Stores
	Registry     *adapter.Registry
	EventBus     *bus.EventBus
	EventLog     *replay.EventLog
	KeyStore     *auth.KeyStore
	MetricsStore *metrics.MetricsStore
	OTelBridge   *wgotel.CollectorBridge

	httpServer *http.Server
	group      *errgroup.Group
	groupCtx   context.Context
	cancel     context.CancelFunc
	pgCloser   func()
}

// NewApp creates and initializes the application components without starting
// any background goroutines or HTTP listeners. It validates config, sets up
// stores, the event bus, and supporting infrastructure.
func NewApp(cfg *config.Config) (*App, error) {
	if cfg == nil {
		cfg = config.Default()
	}

	logger := newLogger(cfg.Log)
	slog.SetDefault(logger)

	if strings.EqualFold(cfg.Database.Driver, "postgres") && cfg.Database.DSN == "" {
		logger.Warn("database.driver is set to 'postgres' but no DSN provided; falling back to in-memory store")
	}

	app := &App{
		Config:   cfg,
		Logger:   logger,
		Registry: adapter.NewRegistry(),
		EventBus: bus.New(256),
		EventLog: replay.NewEventLog(7 * 24 * time.Hour),
		KeyStore: auth.NewKeyStore(),
	}

	if err := app.initStores(); err != nil {
		return nil, err
	}

	otelCfg := wgotel.Config{
		Enabled:     cfg.OpenTelemetry.Enabled,
		Endpoint:    cfg.OpenTelemetry.Endpoint,
		ServiceName: cfg.OpenTelemetry.ServiceName,
		SampleRate:  cfg.OpenTelemetry.SampleRate,
	}
	app.OTelBridge = wgotel.NewCollectorBridge(otelCfg)
	app.MetricsStore = metrics.NewMetricsStore(30 * 24 * time.Hour)

	return app, nil
}

// Start begins all background goroutines (normalizer, adapters, detection
// engine, metrics recorder, SLO computer, OTel bridge) and starts the HTTP
// server. It blocks until the context is cancelled or the server fails.
func (a *App) Start(ctx context.Context) error {
	ctx, a.cancel = signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	a.group, a.groupCtx = errgroup.WithContext(ctx)

	// Normalizer
	normalizer := normalize.New(a.Stores.Queues, a.Stores.Jobs, a.Stores.Attempts, a.Stores.Workers)
	subscription := a.EventBus.Subscribe()
	a.group.Go(func() error {
		defer slog.Debug("normalizer goroutine stopped")
		for {
			select {
			case <-a.groupCtx.Done():
				return nil
			case envelope, ok := <-subscription:
				if !ok {
					return nil
				}
				if err := a.EventLog.Append(envelope); err != nil {
					slog.Error("failed to append event to log", "error", err)
				}
				if err := normalizer.Process(a.groupCtx, envelope); err != nil && !errors.Is(err, context.Canceled) {
					a.Logger.Error("failed to normalize envelope", "event_id", envelope.EventID, "event_type", envelope.EventType, "error", err)
				}
			}
		}
	})

	// Metrics recorder
	metricsRecorder := metrics.NewRecorder(a.Stores.Queues, a.Stores.Workers, a.MetricsStore)
	a.group.Go(func() error {
		if err := metricsRecorder.Run(a.groupCtx); err != nil && !errors.Is(err, context.Canceled) {
			a.Logger.Error("metrics recorder stopped", "error", err)
		}
		return nil
	})

	// SLO computer
	if a.Stores.SLOs != nil {
		sloComputer := slo.NewComputer(a.Stores.SLOs, a.Stores.Queues)
		a.group.Go(func() error {
			if err := sloComputer.Run(a.groupCtx); err != nil && !errors.Is(err, context.Canceled) {
				a.Logger.Error("SLO computer stopped", "error", err)
			}
			return nil
		})
	}

	// OTel bridge
	if a.Config.OpenTelemetry.Enabled {
		a.group.Go(func() error {
			if err := a.OTelBridge.Run(a.groupCtx); err != nil && !errors.Is(err, context.Canceled) {
				a.Logger.Error("OTel bridge stopped", "error", err)
			}
			return nil
		})
		a.Logger.Info("OpenTelemetry integration enabled", "endpoint", a.Config.OpenTelemetry.Endpoint)
	}

	return nil
}

// Shutdown gracefully stops the HTTP server and waits for background
// goroutines to complete.
func (a *App) Shutdown() error {
	if a.cancel != nil {
		a.cancel()
	}

	a.EventBus.Close()

	var errs []error

	if a.httpServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.httpServer.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown http server: %w", err))
		}
	}

	if a.group != nil {
		if err := a.group.Wait(); err != nil {
			errs = append(errs, fmt.Errorf("goroutine group: %w", err))
		}
	}

	if a.pgCloser != nil {
		a.pgCloser()
	}

	a.Logger.Info("WorkerGraph server stopped")
	return errors.Join(errs...)
}

func (a *App) initStores() error {
	cfg := a.Config
	ctx := context.Background()

	if strings.EqualFold(cfg.Database.Driver, "postgres") && cfg.Database.DSN != "" {
		pg, err := pgstore.NewStore(cfg.Database.DSN)
		if err != nil {
			return fmt.Errorf("postgres: connect: %w", err)
		}
		a.pgCloser = func() { pg.Close() }
		if err := pg.Migrate(ctx); err != nil {
			return fmt.Errorf("postgres: migrate: %w", err)
		}
		a.Logger.Info("using PostgreSQL store", "dsn", maskDSN(cfg.Database.DSN))
		a.Stores = Stores{
			Queues: pg.Queues(), Jobs: pg.Jobs(), Attempts: pg.Attempts(),
			Workers: pg.Workers(), Pools: pg.WorkerPools(), Incidents: pg.Incidents(),
			Policies: pg.Policies(), Remediations: pg.Remediations(),
			Deployments: pg.Deployments(), Owners: pg.Owners(), Audit: pg.Audit(),
			Graph: pg.Graph(), SLOs: pg.SLOs(),
		}
	} else {
		m := memory.NewStore()
		a.Stores = Stores{
			Queues: m.Queues(), Jobs: m.Jobs(), Attempts: m.Attempts(),
			Workers: m.Workers(), Pools: m.WorkerPools(), Incidents: m.Incidents(),
			Policies: m.Policies(), Remediations: m.Remediations(),
			Deployments: m.Deployments(), Owners: m.Owners(), Audit: m.Audit(),
			Graph: m.Graph(), SLOs: m.SLOs(),
		}
	}
	return nil
}

func newLogger(cfg config.LogConfig) *slog.Logger {
	level := new(slog.LevelVar)
	level.Set(parseLevel(cfg.Level))
	options := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(cfg.Format, "json") {
		return slog.New(slog.NewJSONHandler(os.Stdout, options))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, options))
}

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func maskDSN(dsn string) string {
	if idx := strings.Index(dsn, "@"); idx > 0 {
		return "***@" + dsn[idx+1:]
	}
	return "***"
}
