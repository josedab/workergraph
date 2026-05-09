// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/workergraph/workergraph/internal/adapter"
	bullmqadapter "github.com/workergraph/workergraph/internal/adapter/bullmq"
	celeryadapter "github.com/workergraph/workergraph/internal/adapter/celery"
	kafkaadapter "github.com/workergraph/workergraph/internal/adapter/kafka"
	k8sadapter "github.com/workergraph/workergraph/internal/adapter/kubernetes"
	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
	sqsadapter "github.com/workergraph/workergraph/internal/adapter/sqs"
	temporaladapter "github.com/workergraph/workergraph/internal/adapter/temporal"
	graphqlapi "github.com/workergraph/workergraph/internal/api/graphql"
	mcp "github.com/workergraph/workergraph/internal/api/mcp"
	rest "github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/config"
	"github.com/workergraph/workergraph/internal/controlplane"
	"github.com/workergraph/workergraph/internal/detect"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
	wgotel "github.com/workergraph/workergraph/internal/otel"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/store"
)

// registerAdapter handles the common adapter registration pattern: parse poll
// interval, register with the registry, and append to the result slice.
func registerAdapter(name, rawInterval string, registry *adapter.Registry, registered *[]registeredAdapter, newAdapter func(time.Duration) adapter.Adapter) error {
	interval, err := parseInterval(rawInterval)
	if err != nil {
		return fmt.Errorf("%s poll interval: %w", name, err)
	}
	a := newAdapter(interval)
	if err := registry.Register(a); err != nil {
		return err
	}
	*registered = append(*registered, registeredAdapter{adapter: a, interval: interval})
	return nil
}

// adapterDescriptor describes an adapter registration entry for table-driven initialization.
type adapterDescriptor struct {
	name         string
	enabled      bool
	pollInterval string
	newAdapter   func(time.Duration) adapter.Adapter
}

func buildAdapters(cfg *config.Config, registry *adapter.Registry) ([]registeredAdapter, error) {
	registered := make([]registeredAdapter, 0, 3)
	descriptors := []adapterDescriptor{
		{
			name: "sidekiq", enabled: cfg.Adapters.Sidekiq.Enabled,
			pollInterval: cfg.Adapters.Sidekiq.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return sidekiqadapter.New(sidekiqadapter.Config{RedisAddr: cfg.Adapters.Sidekiq.RedisAddr, RedisPassword: cfg.Adapters.Sidekiq.RedisPassword, RedisDB: cfg.Adapters.Sidekiq.RedisDB, RedisTLS: cfg.Adapters.Sidekiq.RedisTLS, Namespace: cfg.Adapters.Sidekiq.Namespace, PollInterval: interval, WorkspaceID: cfg.Adapters.Sidekiq.WorkspaceID, DemoMode: cfg.Adapters.Sidekiq.DemoMode})
			},
		},
		{
			name: "celery", enabled: cfg.Adapters.Celery.Enabled,
			pollInterval: cfg.Adapters.Celery.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return celeryadapter.New(celeryadapter.Config{BrokerURL: cfg.Adapters.Celery.BrokerURL, ResultBackend: cfg.Adapters.Celery.ResultBackend, RedisAddr: cfg.Adapters.Celery.RedisAddr, RedisPassword: cfg.Adapters.Celery.RedisPassword, RedisDB: cfg.Adapters.Celery.RedisDB, RedisTLS: cfg.Adapters.Celery.RedisTLS, SentinelAddrs: cfg.Adapters.Celery.SentinelAddrs, SentinelMaster: cfg.Adapters.Celery.SentinelMaster, PoolSize: cfg.Adapters.Celery.PoolSize, PollInterval: interval, WorkspaceID: cfg.Adapters.Celery.WorkspaceID, DemoMode: cfg.Adapters.Celery.DemoMode})
			},
		},
		{
			name: "bullmq", enabled: cfg.Adapters.BullMQ.Enabled,
			pollInterval: cfg.Adapters.BullMQ.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return bullmqadapter.New(bullmqadapter.Config{RedisAddr: cfg.Adapters.BullMQ.RedisAddr, RedisPassword: cfg.Adapters.BullMQ.RedisPassword, RedisDB: cfg.Adapters.BullMQ.RedisDB, RedisTLS: cfg.Adapters.BullMQ.RedisTLS, QueuePrefix: cfg.Adapters.BullMQ.QueuePrefix, QueueNames: cfg.Adapters.BullMQ.QueueNames, PollInterval: interval, WorkspaceID: cfg.Adapters.BullMQ.WorkspaceID, DemoMode: cfg.Adapters.BullMQ.DemoMode})
			},
		},
		{
			name: "kubernetes", enabled: cfg.Adapters.Kubernetes.Enabled,
			pollInterval: cfg.Adapters.Kubernetes.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return k8sadapter.New(k8sadapter.Config{APIServer: cfg.Adapters.Kubernetes.APIServer, BearerToken: cfg.Adapters.Kubernetes.BearerToken, Namespace: cfg.Adapters.Kubernetes.Namespace, PollInterval: interval, WorkspaceID: cfg.Adapters.Kubernetes.WorkspaceID, Insecure: cfg.Adapters.Kubernetes.Insecure})
			},
		},
		{
			name: "temporal", enabled: cfg.Adapters.Temporal.Enabled,
			pollInterval: cfg.Adapters.Temporal.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return temporaladapter.New(temporaladapter.Config{HostPort: cfg.Adapters.Temporal.HostPort, Namespace: cfg.Adapters.Temporal.Namespace, PollInterval: interval, WorkspaceID: cfg.Adapters.Temporal.WorkspaceID, DemoMode: cfg.Adapters.Temporal.DemoMode, APIURL: cfg.Adapters.Temporal.APIURL})
			},
		},
		{
			name: "sqs", enabled: cfg.Adapters.SQS.Enabled,
			pollInterval: cfg.Adapters.SQS.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return sqsadapter.New(sqsadapter.Config{Region: cfg.Adapters.SQS.Region, QueueURLs: cfg.Adapters.SQS.QueueURLs, PollInterval: interval, WorkspaceID: cfg.Adapters.SQS.WorkspaceID, DemoMode: cfg.Adapters.SQS.DemoMode, Endpoint: cfg.Adapters.SQS.Endpoint})
			},
		},
		{
			name: "kafka", enabled: cfg.Adapters.Kafka.Enabled,
			pollInterval: cfg.Adapters.Kafka.PollInterval,
			newAdapter: func(interval time.Duration) adapter.Adapter {
				return kafkaadapter.New(kafkaadapter.Config{Brokers: cfg.Adapters.Kafka.Brokers, GroupID: cfg.Adapters.Kafka.GroupID, Topics: cfg.Adapters.Kafka.Topics, PollInterval: interval, WorkspaceID: cfg.Adapters.Kafka.WorkspaceID, DemoMode: cfg.Adapters.Kafka.DemoMode, AdminURL: cfg.Adapters.Kafka.AdminURL})
			},
		},
	}
	for _, d := range descriptors {
		if !d.enabled {
			continue
		}
		if err := registerAdapter(d.name, d.pollInterval, registry, &registered, d.newAdapter); err != nil {
			return nil, err
		}
	}
	return registered, nil
}

func startPolling(ctx context.Context, candidate adapter.Adapter, interval time.Duration, eventBus *bus.EventBus, logger *slog.Logger, g *errgroup.Group) {
	g.Go(func() error {
		defer slog.Debug("adapter poll goroutine stopped", "adapter", candidate.Name())
		var since time.Time
		consecutiveFailures := 0
		const maxBackoff = 5 * time.Minute

		poll := func() {
			envelopes, err := candidate.Poll(ctx, since)
			since = time.Now().UTC()
			if err != nil {
				consecutiveFailures++
				backoff := time.Duration(1<<min(consecutiveFailures, 8)) * time.Second
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				logger.Error("adapter poll failed", "adapter", candidate.Name(), "error", err, "consecutive_failures", consecutiveFailures, "backoff", backoff)
				select {
				case <-ctx.Done():
				case <-time.After(backoff):
				}
				return
			}
			consecutiveFailures = 0
			for _, envelope := range envelopes {
				eventBus.Publish(envelope)
			}
			logger.Debug("adapter poll completed", "adapter", candidate.Name(), "events", len(envelopes))
		}
		poll()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				poll()
			}
		}
	})
}

func parseInterval(raw string) (time.Duration, error) {
	if raw == "" {
		return 15 * time.Second, nil
	}
	return time.ParseDuration(raw)
}

func adapterNames(adapters []registeredAdapter) []string {
	names := make([]string, 0, len(adapters))
	for _, candidate := range adapters {
		names = append(names, candidate.adapter.Name())
	}
	return names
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

func buildSharedMiddleware(cfg *config.Config, keyStore *auth.KeyStore) []func(http.Handler) http.Handler {
	mw := []func(http.Handler) http.Handler{
		apimiddleware.Logger,
		apimiddleware.Recovery,
		apimiddleware.SecurityHeaders,
		apimiddleware.CORS(cfg.Server.CORSOrigins),
		apimiddleware.RequestID,
	}
	if cfg.Server.RateLimit > 0 {
		mw = append(mw, apimiddleware.RateLimiter(cfg.Server.RateLimit))
	}
	if cfg.Server.APIKey != "" {
		mw = append(mw, apimiddleware.APIKeyAuth(cfg.Server.APIKey, "/health"))
	}
	if cfg.Server.Auth.Enabled && keyStore != nil {
		mw = append(mw, apimiddleware.RBACAuth(keyStore, "/health", "/metrics"))
	}
	if !cfg.Server.Auth.Enabled {
		slog.Warn("⚠️  Authentication is DISABLED — all endpoints are publicly accessible. Set server.auth.enabled=true or WG_AUTH_ENABLED=true for production use.")
	}
	return mw
}

func applyMiddleware(handler http.Handler, mws []func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		handler = mws[i](handler)
	}
	return handler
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

// safeGo runs fn in a goroutine with panic recovery so that a panic in a
// background goroutine does not crash the entire server process.
func safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic recovered in background goroutine", "goroutine", name, "error", r)
			}
		}()
		fn()
	}()
}

// buildDetectionEngine creates and configures the anomaly detection engine
// with the standard set of detectors.
func buildDetectionEngine(queues store.QueueStore, workers store.WorkerStore, incidents store.IncidentStore) *detect.Engine {
	engine := detect.NewEngine(queues, workers, incidents, 10*time.Second)
	engine.Register(detect.NewBacklogGrowthDetector(15))
	engine.Register(detect.NewRetryStormDetector(0.25))
	engine.Register(detect.NewStalledQueueDetector(15, 60))
	engine.Register(detect.NewHeartbeatGapDetector(45 * time.Second))
	engine.Register(detect.NewDeadLetterSurgeDetector(nil, 5))

	// ML-based anomaly detectors
	mlBuffer := detect.NewMetricBuffer(2000, 48*time.Hour)
	engine.Register(detect.NewIsolationForestDetector(mlBuffer, 0.65))
	engine.Register(detect.NewDBSCANDetector(mlBuffer, 2.0, 3))
	return engine
}

// buildRemediationExecutors registers one remediation executor per enabled
// adapter technology, reusing the same connection settings already
// configured for that technology's polling adapter. Technologies with no
// dedicated executor (or that aren't enabled) fall back to nothing here;
// buildRemediationEngine adds a generic logging executor as a safety net so
// unregistered technologies still produce an auditable (non-fatal) result
// instead of failing plan execution outright.
func buildRemediationExecutors(cfg *config.Config, engine *remediation.Engine) {
	if cfg.Adapters.Sidekiq.Enabled {
		engine.RegisterExecutor(remediation.NewSidekiqExecutor(remediation.SidekiqConfig{
			RedisAddr:     cfg.Adapters.Sidekiq.RedisAddr,
			RedisPassword: cfg.Adapters.Sidekiq.RedisPassword,
			RedisDB:       cfg.Adapters.Sidekiq.RedisDB,
			Namespace:     cfg.Adapters.Sidekiq.Namespace,
		}))
	}
	if cfg.Adapters.Celery.Enabled {
		engine.RegisterExecutor(remediation.NewCeleryExecutor(remediation.CeleryConfig{
			BrokerURL: cfg.Adapters.Celery.BrokerURL,
			RedisAddr: cfg.Adapters.Celery.RedisAddr,
		}))
	}
	if cfg.Adapters.BullMQ.Enabled {
		engine.RegisterExecutor(remediation.NewBullMQExecutor(remediation.BullMQConfig{
			RedisAddr:     cfg.Adapters.BullMQ.RedisAddr,
			RedisPassword: cfg.Adapters.BullMQ.RedisPassword,
			QueuePrefix:   cfg.Adapters.BullMQ.QueuePrefix,
		}))
	}
	if cfg.Adapters.Kubernetes.Enabled {
		engine.RegisterExecutor(remediation.NewKubernetesExecutor(remediation.KubernetesConfig{
			APIServer:   cfg.Adapters.Kubernetes.APIServer,
			BearerToken: cfg.Adapters.Kubernetes.BearerToken,
			Namespace:   cfg.Adapters.Kubernetes.Namespace,
			Insecure:    cfg.Adapters.Kubernetes.Insecure,
		}))
	}
	// Generic fallback for any technology without a dedicated executor above
	// (or when no adapters are enabled at all, e.g. in tests): it always
	// succeeds and logs/records the action rather than mutating anything,
	// which keeps the loop from failing outright on unconfigured tech.
	engine.RegisterExecutor(remediation.NewGenericExecutor(domain.TechnologyGeneric))
}

// buildRemediationLoop constructs the remediation engine and autonomous
// resolution loop described by cfg.Remediation, or returns (nil, nil) if
// the feature is disabled. It shares the RCA and playbook engines already
// owned by restHandler so playbooks registered at runtime via the REST API
// take effect immediately, rather than being frozen at server startup.
func buildRemediationLoop(cfg *config.Config, incidents store.IncidentStore, queues store.QueueStore, remediations store.RemediationStore, audit store.AuditStore, restHandler *rest.Handler) (*remediation.Engine, *remediation.ResolutionLoop, error) {
	if !cfg.Remediation.Enabled {
		return nil, nil, nil
	}

	pollInterval, err := time.ParseDuration(cfg.Remediation.PollInterval)
	if err != nil {
		return nil, nil, fmt.Errorf("remediation poll interval: %w", err)
	}
	verificationDelay, err := time.ParseDuration(cfg.Remediation.VerificationDelay)
	if err != nil {
		return nil, nil, fmt.Errorf("remediation verification delay: %w", err)
	}

	engine := remediation.NewEngine(remediations, audit)
	buildRemediationExecutors(cfg, engine)

	loopCfg := remediation.LoopConfig{
		PollInterval:       pollInterval,
		VerificationDelay:  verificationDelay,
		MaxRetries:         cfg.Remediation.MaxRetries,
		AutoApproveMaxSev:  domain.IncidentSeverity(strings.ToLower(cfg.Remediation.AutoApproveMaxSeverity)),
		EnableLLMFallback:  cfg.Remediation.EnableLLMFallback,
		DryRun:             cfg.Remediation.DryRun,
		VerificationPoints: []time.Duration{30 * time.Second, 60 * time.Second, 5 * time.Minute},
		MaxAttemptsPerHour: cfg.Remediation.MaxAttemptsPerHour,
		TrustThreshold:     cfg.Remediation.TrustThreshold,
	}

	loop := remediation.NewResolutionLoop(
		loopCfg,
		engine,
		restHandler.RCAEngine(),
		restHandler.PlaybookEngine(),
		incidents,
		queues,
		audit,
	)
	return engine, loop, nil
}

// apiDeps groups store and service dependencies needed to build the API mux.
type apiDeps struct {
	queues    store.QueueStore
	jobs      store.JobStore
	attempts  store.AttemptStore
	workers   store.WorkerStore
	pools     store.WorkerPoolStore
	incidents store.IncidentStore
	policies  store.PolicyStore
	owners    store.OwnerStore
}

// buildAPIMux assembles the top-level HTTP mux with REST, GraphQL, MCP,
// OTel, and control plane routes.
func buildAPIMux(cfg *config.Config, restHandler *rest.Handler, deps apiDeps, eventBus *bus.EventBus, keyStore *auth.KeyStore, otelBridge *wgotel.CollectorBridge) *http.ServeMux {
	restRouter := rest.NewRouter(restHandler, rest.RouterConfig{
		CORSOrigins: cfg.Server.CORSOrigins,
		APIKey:      cfg.Server.APIKey,
		RateLimit:   cfg.Server.RateLimit,
		KeyStore:    keyStore,
		AuthEnabled: cfg.Server.Auth.Enabled,
	})
	graphqlServer := graphqlapi.NewServer(deps.queues, deps.jobs, deps.attempts, deps.workers, deps.pools, deps.incidents, deps.policies, deps.owners, graphqlapi.WithDevMode(cfg.Server.DevMode))
	graphqlSubs := graphqlapi.NewSubscriptionHandler(eventBus)
	mcpServer := mcp.NewServer(deps.queues, deps.jobs, deps.attempts, deps.workers, deps.incidents, deps.policies, deps.owners, keyStore)

	sharedMiddleware := buildSharedMiddleware(cfg, keyStore)
	wrappedGraphQL := applyMiddleware(graphqlServer.Handler(), sharedMiddleware)
	wrappedMCP := applyMiddleware(mcpServer.HTTPHandler(), sharedMiddleware)

	mux := http.NewServeMux()
	mux.Handle("/graphql", wrappedGraphQL)
	mux.Handle("/graphql/stream", applyMiddleware(graphqlSubs, sharedMiddleware))
	mux.Handle("/mcp", wrappedMCP)
	mux.Handle("/v1/otel/ingest", applyMiddleware(otelBridge.Receiver.HTTPHandler(), sharedMiddleware))
	mux.Handle("/v1/otel/topology", applyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edges := otelBridge.Topology.GetTopology()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": edges})
	}), sharedMiddleware))
	cpHandler := controlplane.New(nil)
	agentHub := controlplane.NewAgentHub(cpHandler, func(env domain.Envelope) {
		eventBus.Publish(env)
	})
	mux.Handle("/cp/", http.StripPrefix("/cp", applyMiddleware(cpHandler.HTTPHandler(), sharedMiddleware)))
	mux.Handle("/cp/v1/agent/", http.StripPrefix("/cp", applyMiddleware(agentHub.HTTPHandler(), sharedMiddleware)))
	mux.Handle("/", restRouter)
	return mux
}
