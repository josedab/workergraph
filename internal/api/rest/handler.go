// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package rest implements the HTTP REST API handlers for WorkerGraph.
package rest

import (
	"fmt"
	"net/http"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/chatops"
	"github.com/workergraph/workergraph/internal/detect"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/federation"
	"github.com/workergraph/workergraph/internal/finops"
	"github.com/workergraph/workergraph/internal/graph"
	"github.com/workergraph/workergraph/internal/metrics"
	"github.com/workergraph/workergraph/internal/notify"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/plugin"
	"github.com/workergraph/workergraph/internal/rca"
	"github.com/workergraph/workergraph/internal/remediation"
	"github.com/workergraph/workergraph/internal/slo"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/store/replay"
	"github.com/workergraph/workergraph/internal/tenant"
	"github.com/workergraph/workergraph/internal/trace"
	"github.com/workergraph/workergraph/internal/warroom"
)

// Handler serves the WorkerGraph REST API, providing endpoints for querying
// queues, jobs, workers, incidents, and managing remediation plans.
type Handler struct {
	queues       store.QueueStore
	jobs         store.JobStore
	attempts     store.AttemptStore
	workers      store.WorkerStore
	pools        store.WorkerPoolStore
	incidents    store.IncidentStore
	policies     store.PolicyStore
	remediations store.RemediationStore
	deployments  store.DeploymentStore
	owners       store.OwnerStore
	audit        store.AuditStore
	graph        store.GraphStore
	adapters     *adapter.Registry
	bus          *bus.EventBus
	metrics      *metrics.MetricsStore
	correlator   *graph.Correlator
	workspaces   *tenant.WorkspaceStore
	playbookEngine *playbook.Engine
	clusterEngine *detect.ClusterEngine
	changeCorrelator *detect.ChangeCorrelator
	sloStore         store.SLOStore
	sloComputer      *slo.Computer
	eventLog         *replay.EventLog
	replayEngine     *replay.ReplayEngine
	costEngine       *finops.CostEngine
	adapterMetrics   *adapter.MetricsTracker
	federationHub    *federation.Hub
	queryParser      *chatops.Parser
	cascadeEngine    *detect.CorrelationEngine
	pluginRegistry   *plugin.Registry
	marketplaceClient *plugin.MarketplaceClient
	traceAssembler   *trace.Assembler
	timeTravelEngine *replay.TimeTravelEngine
	alertRouter      *notify.AlertRouter
	fingerprintLib   *detect.FingerprintLibrary
	meshHub          *federation.MeshHub
	warRoomStore     *warroom.RoomStore
	warRoomSync      *warroom.SyncHub
	correlationEngine *graph.CorrelationEngine
	rcaEngine         *rca.Engine
	lineageTracker    *trace.LineageTracker

	// resolutionLoop and its remediation engine are optional: they are only
	// set (via SetResolutionLoop) when the autonomous remediation feature is
	// enabled in config. When nil, the approval/status endpoints report that
	// the feature is disabled rather than panicking.
	resolutionLoop    *remediation.ResolutionLoop
	remediationEngine *remediation.Engine
}

// SetResolutionLoop wires the autonomous resolution loop (and the
// remediation engine that backs it) into the handler so the approval and
// status REST endpoints can inspect and act on it. It is called once during
// server startup when remediation.enabled is true; if never called, the
// corresponding endpoints respond that the feature is disabled.
func (h *Handler) SetResolutionLoop(loop *remediation.ResolutionLoop, engine *remediation.Engine) {
	h.resolutionLoop = loop
	h.remediationEngine = engine
}

type remediationActionRequest struct {
	Type       string                 `json:"type"`
	Target     string                 `json:"target"`
	Parameters map[string]interface{} `json:"parameters"`
}

type remediationPlanRequest struct {
	IncidentID       string                     `json:"incident_id"`
	RequestedActions []remediationActionRequest `json:"requested_actions"`
}

// NewHandler creates a new Handler with all required store and service dependencies.
func NewHandler(
	queues store.QueueStore,
	jobs store.JobStore,
	attempts store.AttemptStore,
	workers store.WorkerStore,
	pools store.WorkerPoolStore,
	incidents store.IncidentStore,
	policies store.PolicyStore,
	remediations store.RemediationStore,
	deployments store.DeploymentStore,
	owners store.OwnerStore,
	audit store.AuditStore,
	graphStore store.GraphStore,
	adapters *adapter.Registry,
	bus *bus.EventBus,
	metricsStore *metrics.MetricsStore,
	sloStore store.SLOStore,
	eventLog *replay.EventLog,
) *Handler {
	depGraph := graph.NewDependencyGraph()
	correlator := graph.NewCorrelator(depGraph, queues, incidents, 5*time.Minute)
	ce := detect.NewClusterEngine(incidents, 15*time.Minute)
	cc := detect.NewChangeCorrelator(deployments, incidents, queues)
	var sc *slo.Computer
	if sloStore != nil {
		sc = slo.NewComputer(sloStore, queues)
	}
	var re *replay.ReplayEngine
	if eventLog != nil {
		re = replay.NewReplayEngine(eventLog)
	}
	costEng := finops.NewCostEngine(nil, queues, workers, owners)
	adapterMet := adapter.NewMetricsTracker(20)
	fedHub := federation.NewHub()
	qParser := chatops.NewParser(queues, incidents, workers)
	cascadeEng := detect.NewCorrelationEngine(queues, incidents, workers)
	traceAsm := trace.NewAssembler(jobs, queues, attempts)
	var tte *replay.TimeTravelEngine
	if eventLog != nil {
		tte = replay.NewTimeTravelEngine(eventLog)
	}
	alertRtr := notify.NewAlertRouter(notify.RoutingConfig{})
	fpLib := detect.NewFingerprintLibrary(0.7)
	meshFed := federation.NewMeshHub("local", "default")
	wrStore := warroom.NewRoomStore()
	wrSync := warroom.NewSyncHub(wrStore)
	corrEng := graph.NewCorrelationEngine(depGraph, queues, incidents, deployments, 5*time.Minute)
	rcaEng := rca.NewEngine(rca.DefaultConfig())
	lineage := trace.NewLineageTracker(jobs, queues, attempts)
	return &Handler{queues: queues, jobs: jobs, attempts: attempts, workers: workers, pools: pools, incidents: incidents, policies: policies, remediations: remediations, deployments: deployments, owners: owners, audit: audit, graph: graphStore, adapters: adapters, bus: bus, metrics: metricsStore, correlator: correlator, workspaces: tenant.NewWorkspaceStore(), playbookEngine: playbook.NewEngine(nil), clusterEngine: ce, changeCorrelator: cc, sloStore: sloStore, sloComputer: sc, eventLog: eventLog, replayEngine: re, costEngine: costEng, adapterMetrics: adapterMet, federationHub: fedHub, queryParser: qParser, cascadeEngine: cascadeEng, pluginRegistry: plugin.NewRegistry(), marketplaceClient: plugin.NewMarketplaceClient(""), traceAssembler: traceAsm, timeTravelEngine: tte, alertRouter: alertRtr, fingerprintLib: fpLib, meshHub: meshFed, warRoomStore: wrStore, warRoomSync: wrSync, correlationEngine: corrEng, rcaEngine: rcaEng, lineageTracker: lineage}
}

// PlaybookEngine returns the handler's playbook engine, so other components
// (such as the autonomous remediation resolution loop) can share the same
// live, API-managed set of registered playbooks instead of maintaining a
// separate, potentially stale copy.
func (h *Handler) PlaybookEngine() *playbook.Engine {
	return h.playbookEngine
}

// RCAEngine returns the handler's root-cause-analysis engine, so other
// components can reuse the same instance rather than constructing a
// duplicate one with its own independent state.
func (h *Handler) RCAEngine() *rca.Engine {
	return h.rcaEngine
}

// RegisterAdapter handles POST /v1/adapters/register. This endpoint is a
// placeholder for future runtime adapter registration and returns 202 Accepted.
func (h *Handler) RegisterAdapter(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending", "message": "runtime adapter registration is not implemented yet"})
}

// ListPolicies handles GET /v1/policies. It returns all configured policies.
func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := storeCtx(r)
	defer cancel()
	policies, err := h.policies.ListPolicies(ctx)
	if err != nil {
		h.writeStoreError(w, err, "failed to list policies")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		filtered := make([]domain.Policy, 0, len(policies))
		for _, p := range policies {
			if p.WorkspaceID == "" || p.WorkspaceID == wsID {
				filtered = append(filtered, p)
			}
		}
		policies = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": policies})
}

// HealthCheck handles GET /health. It returns server status, adapter health,
// and the count of dropped events on the event bus.
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "generated_at": time.Now().UTC(), "adapters": h.adapterHealth(r), "events_dropped": h.droppedEvents()})
}

// Metrics handles GET /metrics. It returns Prometheus-compatible metrics
// including queue, incident, worker counts, and dropped event totals.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := storeCtx(r)
	defer cancel()
	var queueCount, incidentCount, workerCount int
	var eventsDropped int64
	wsID := callerWorkspaceID(r.Context())

	if h.queues != nil {
		if queues, err := h.queues.ListQueues(ctx, domain.QueueFilters{WorkspaceID: wsID}); err == nil {
			queueCount = len(queues)
		}
	}
	if h.incidents != nil {
		if incidents, err := h.incidents.ListIncidents(ctx, domain.IncidentFilters{WorkspaceID: wsID}); err == nil {
			incidentCount = len(incidents)
		}
	}
	if h.workers != nil {
		if workers, err := h.workers.ListWorkers(ctx, domain.WorkerFilters{WorkspaceID: wsID}); err == nil {
			workerCount = len(workers)
		}
	}
	eventsDropped = h.droppedEvents()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "# HELP workergraph_queues_total Total number of tracked queues.\n")
	fmt.Fprintf(w, "# TYPE workergraph_queues_total gauge\n")
	fmt.Fprintf(w, "workergraph_queues_total %d\n", queueCount)
	fmt.Fprintf(w, "# HELP workergraph_incidents_total Total number of tracked incidents.\n")
	fmt.Fprintf(w, "# TYPE workergraph_incidents_total gauge\n")
	fmt.Fprintf(w, "workergraph_incidents_total %d\n", incidentCount)
	fmt.Fprintf(w, "# HELP workergraph_workers_total Total number of tracked workers.\n")
	fmt.Fprintf(w, "# TYPE workergraph_workers_total gauge\n")
	fmt.Fprintf(w, "workergraph_workers_total %d\n", workerCount)
	fmt.Fprintf(w, "# HELP workergraph_events_dropped_total Total number of dropped events on the event bus.\n")
	fmt.Fprintf(w, "# TYPE workergraph_events_dropped_total counter\n")
	fmt.Fprintf(w, "workergraph_events_dropped_total %d\n", eventsDropped)
}

// GetAdaptersHealth handles GET /v1/adapters/health. It returns the health
// status and quality metrics of all registered adapters.
func (h *Handler) GetAdaptersHealth(w http.ResponseWriter, r *http.Request) {
	health := h.adapterHealth(r)
	response := make(map[string]any, len(health))
	for name, status := range health {
		entry := map[string]any{
			"healthy":        status.Healthy,
			"message":        status.Message,
			"last_check_at":  status.LastCheckAt,
		}
		if h.adapterMetrics != nil {
			m := h.adapterMetrics.GetMetrics(name)
			entry["quality_score"] = m.QualityScore
			entry["envelope_count"] = m.EnvelopeCount
			entry["error_count"] = m.ErrorCount
			entry["last_envelope_at"] = m.LastEnvelopeAt
			entry["disabled"] = m.Disabled
			entry["entity_type_coverage"] = m.EntityTypeCoverage
		}
		response[name] = entry
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": response})
}


