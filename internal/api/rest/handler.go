package rest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/chatops"
	"github.com/workergraph/workergraph/internal/detect"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/federation"
	"github.com/workergraph/workergraph/internal/finops"
	"github.com/workergraph/workergraph/internal/forecast"
	"github.com/workergraph/workergraph/internal/graph"
	"github.com/workergraph/workergraph/internal/metrics"
	"github.com/workergraph/workergraph/internal/playbook"
	"github.com/workergraph/workergraph/internal/slo"
	"github.com/workergraph/workergraph/internal/store"
	"github.com/workergraph/workergraph/internal/store/replay"
	"github.com/workergraph/workergraph/internal/tenant"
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
	return &Handler{queues: queues, jobs: jobs, attempts: attempts, workers: workers, pools: pools, incidents: incidents, policies: policies, remediations: remediations, deployments: deployments, owners: owners, audit: audit, graph: graphStore, adapters: adapters, bus: bus, metrics: metricsStore, correlator: correlator, workspaces: tenant.NewWorkspaceStore(), playbookEngine: playbook.NewEngine(nil), clusterEngine: ce, changeCorrelator: cc, sloStore: sloStore, sloComputer: sc, eventLog: eventLog, replayEngine: re, costEngine: costEng, adapterMetrics: adapterMet, federationHub: fedHub, queryParser: qParser}
}

// CreateWorkspace handles POST /v1/workspaces.
func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Name       string `json:"name"`
		OwnerEmail string `json:"owner_email"`
		Plan       string `json:"plan"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	ws := tenant.Workspace{Name: req.Name, OwnerEmail: req.OwnerEmail, Plan: req.Plan}
	if ws.Plan == "" {
		ws.Plan = "free"
	}
	if err := h.workspaces.Create(ws); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

// ListWorkspaces handles GET /v1/workspaces.
func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"data": h.workspaces.List()})
}

// InviteToWorkspace handles POST /v1/workspaces/{workspace_id}/invitations.
func (h *Handler) InviteToWorkspace(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	wsID := chi.URLParam(r, "workspace_id")
	if wsID == "" {
		writeError(w, http.StatusBadRequest, "workspace_id is required")
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Email == "" {
		writeError(w, http.StatusBadRequest, "email is required")
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	inv := tenant.Invitation{WorkspaceID: wsID, Email: req.Email, Role: req.Role}
	if err := h.workspaces.CreateInvitation(inv); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

// ValidatePlaybook handles POST /v1/playbooks/validate. It validates a YAML playbook.
func (h *Handler) ValidatePlaybook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	pb, err := playbook.Parse(body)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	if err := pb.Validate(); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "playbook": pb})
}

// ListPlaybookExecutions handles GET /v1/playbooks/executions.
func (h *Handler) ListPlaybookExecutions(w http.ResponseWriter, r *http.Request) {
	if h.playbookEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.playbookEngine.ListExecutions()})
}

// GetIncidentRootCause handles GET /v1/incidents/{incident_id}/root-cause.
// It performs root cause analysis using the correlation engine.
func (h *Handler) GetIncidentRootCause(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.correlator == nil {
		writeError(w, http.StatusServiceUnavailable, "root cause analysis not available")
		return
	}
	rc, err := h.correlator.AnalyzeRootCause(r.Context(), incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to analyze root cause")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": rc})
}

// ListQueues handles GET /v1/queues. It returns queues filtered by environment,
// risk level, status, owner, and technology with pagination support.
func (h *Handler) ListQueues(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	riskLevel := domain.RiskLevel(r.URL.Query().Get("risk_level"))
	if !riskLevel.Valid() {
		writeError(w, http.StatusBadRequest, "invalid risk_level value")
		return
	}
	status := domain.QueueStatus(r.URL.Query().Get("status"))
	if !status.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	technology := domain.Technology(r.URL.Query().Get("technology"))
	if !technology.Valid() {
		writeError(w, http.StatusBadRequest, "invalid technology value")
		return
	}
	queues, err := h.queues.ListQueues(r.Context(), domain.QueueFilters{Environment: r.URL.Query().Get("environment"), RiskLevel: riskLevel, Status: status, OwnerID: r.URL.Query().Get("owner_id"), Technology: technology, Limit: limit, Offset: offset})
	if err != nil {
		h.writeStoreError(w, err, "failed to list queues")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": queues})
}

// GetQueue handles GET /v1/queues/{queue_id}. It returns queue details along
// with the associated owner and policies when available.
func (h *Handler) GetQueue(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}
	queue, err := h.queues.GetQueue(r.Context(), queueID)
	if err != nil {
		h.writeStoreError(w, err, "queue not found")
		return
	}
	response := map[string]any{"data": queue}
	if h.owners != nil && queue.OwnerID != "" {
		if owner, ok, err := h.findOwner(r.Context(), queue.OwnerID); err == nil && ok {
			response["owner"] = owner
		}
	}
	if h.policies != nil && len(queue.PolicyIDs) > 0 {
		if policies, err := h.policies.ListPolicies(r.Context()); err == nil {
			selected := make([]domain.Policy, 0, len(queue.PolicyIDs))
			for _, policy := range policies {
				for _, id := range queue.PolicyIDs {
					if policy.ID == id {
						selected = append(selected, policy)
						break
					}
				}
			}
			response["policies"] = selected
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// GetJob handles GET /v1/jobs/{job_id}. It returns the job, its attempts,
// the parent queue, and the queue owner.
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "job_id")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "job_id is required")
		return
	}
	job, err := h.jobs.GetJob(r.Context(), jobID)
	if err != nil {
		h.writeStoreError(w, err, "job not found")
		return
	}
	attempts, err := h.findAttemptsByJob(r.Context(), job.ID)
	if err != nil {
		h.writeStoreError(w, err, "failed to load job attempts")
		return
	}
	response := map[string]any{"job": job, "attempts": attempts}
	if queue, err := h.queues.GetQueue(r.Context(), job.QueueID); err == nil {
		response["queue"] = queue
		if owner, ok, err := h.findOwner(r.Context(), queue.OwnerID); err == nil && ok {
			response["owner"] = owner
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// ListWorkers handles GET /v1/workers. It returns workers and their associated
// pools, filtered by pool_id, status, region, and technology.
func (h *Handler) ListWorkers(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	workerStatus := domain.WorkerStatus(r.URL.Query().Get("status"))
	if !workerStatus.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	workerTech := domain.Technology(r.URL.Query().Get("technology"))
	if !workerTech.Valid() {
		writeError(w, http.StatusBadRequest, "invalid technology value")
		return
	}
	filters := domain.WorkerFilters{PoolID: r.URL.Query().Get("pool_id"), Status: workerStatus, Region: r.URL.Query().Get("region"), Technology: workerTech, Limit: limit, Offset: offset}
	workers, err := h.workers.ListWorkers(r.Context(), filters)
	if err != nil {
		h.writeStoreError(w, err, "failed to list workers")
		return
	}
	pools := []domain.WorkerPool{}
	if h.pools != nil {
		if items, err := h.pools.ListWorkerPools(r.Context()); err == nil {
			for _, pool := range items {
				if filters.PoolID != "" && pool.ID != filters.PoolID {
					continue
				}
				pools = append(pools, pool)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"workers": workers, "pools": pools}})
}

// ListIncidents handles GET /v1/incidents. It returns incidents filtered by
// status, severity, and queue_id with pagination support.
func (h *Handler) ListIncidents(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	incStatus := domain.IncidentStatus(r.URL.Query().Get("status"))
	if !incStatus.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	incSeverity := domain.IncidentSeverity(r.URL.Query().Get("severity"))
	if !incSeverity.Valid() {
		writeError(w, http.StatusBadRequest, "invalid severity value")
		return
	}
	incidents, err := h.incidents.ListIncidents(r.Context(), domain.IncidentFilters{Status: incStatus, Severity: incSeverity, QueueID: r.URL.Query().Get("queue_id"), Limit: limit, Offset: offset})
	if err != nil {
		h.writeStoreError(w, err, "failed to list incidents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": incidents})
}

// GetIncident handles GET /v1/incidents/{incident_id}. It returns incident
// details along with associated remediation plans and audit entries.
func (h *Handler) GetIncident(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	incident, err := h.incidents.GetIncident(r.Context(), incidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}
	response := map[string]any{"data": incident}
	if h.remediations != nil {
		if plans, err := h.findRemediationPlans(r.Context(), incidentID); err == nil {
			response["remediations"] = plans
		}
	}
	if h.audit != nil {
		if entries, err := h.findAuditEntries(r.Context(), "incident", incidentID, 20); err == nil {
			response["audit"] = entries
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// GraphQuery handles POST /v1/graph/query. It executes a graph query against
// the operational graph and returns matching nodes and edges.
func (h *Handler) GraphQuery(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var query domain.GraphQuery
	if err := json.Unmarshal(payload, &query); err != nil || query.Entity == "" {
		var wrapped struct {
			Query domain.GraphQuery `json:"query"`
		}
		if wrapErr := json.Unmarshal(payload, &wrapped); wrapErr != nil || wrapped.Query.Entity == "" {
			writeError(w, http.StatusBadRequest, "invalid graph query payload")
			return
		}
		query = wrapped.Query
	}
	resp, err := h.graph.QueryGraph(r.Context(), query)
	if err != nil {
		h.writeStoreError(w, err, "failed to execute graph query")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": resp})
}

// PlanRemediation handles POST /v1/remediations/plan. It creates a new
// remediation plan with ordered steps, rollback instructions, and audit entry.
func (h *Handler) PlanRemediation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req remediationPlanRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.IncidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if len(req.RequestedActions) == 0 {
		writeError(w, http.StatusBadRequest, "requested_actions is required")
		return
	}
	for _, action := range req.RequestedActions {
		if err := validateActionParams(action.Type, action.Parameters); err != nil {
			writeError(w, http.StatusBadRequest, "invalid action parameters")
			return
		}
	}
	incident, err := h.incidents.GetIncident(r.Context(), req.IncidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}
	evidence := make([]string, 0)
	for _, finding := range incident.Findings {
		if finding.Summary != "" {
			evidence = append(evidence, finding.Summary)
		}
		evidence = append(evidence, finding.EvidenceRefs...)
	}
	if len(evidence) == 0 {
		evidence = []string{"requested actions captured from API request"}
	}
	steps := make([]domain.RemediationStep, 0, len(req.RequestedActions))
	rollback := make([]string, 0, len(req.RequestedActions))
	for i, action := range req.RequestedActions {
		steps = append(steps, domain.RemediationStep{Step: i + 1, Action: action.Type, Target: action.Target, ExpectedEffect: expectedEffect(action.Type), Parameters: action.Parameters})
		rollback = append(rollback, rollbackAction(action.Type, action.Target, action.Parameters))
	}
	plan := domain.RemediationPlan{ID: newID("plan"), WorkspaceID: incident.WorkspaceID, IncidentID: req.IncidentID, RiskLevel: domain.RiskLevelMedium, Status: "approval_required", Summary: fmt.Sprintf("Execute %d requested remediation action(s) for incident %s.", len(req.RequestedActions), req.IncidentID), RequiredApprovals: []string{"operator", "queue_owner"}, Steps: steps, Rollback: rollback, Evidence: evidence, CreatedBy: "api", CreatedAt: time.Now().UTC()}
	if err := h.remediations.UpsertRemediationPlan(r.Context(), plan); err != nil {
		h.writeStoreError(w, err, "failed to create remediation plan")
		return
	}
	if h.audit != nil {
		if err := h.audit.AppendAuditEntry(r.Context(), domain.AuditEntry{ID: newID("audit"), WorkspaceID: incident.WorkspaceID, Action: "remediation_plan_created", Actor: "api", TargetType: "remediation_plan", TargetID: plan.ID, Detail: map[string]interface{}{"incident_id": req.IncidentID, "status": plan.Status}, CreatedAt: time.Now().UTC()}); err != nil {
			slog.Error("failed to write audit entry", "action", "remediation_plan_created", "error", err)
		}
	}
	writeJSON(w, http.StatusCreated, plan)
}

// ApproveRemediation handles POST /v1/remediations/{id}/approve. It transitions
// a remediation plan to "approved" status and records an audit entry.
func (h *Handler) ApproveRemediation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	planID := chi.URLParam(r, "id")
	if planID == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	plan, ok, err := h.findRemediationPlan(r.Context(), planID)
	if err != nil {
		h.writeStoreError(w, err, "failed to load remediation plan")
		return
	}
	if !ok {
		h.writeStoreError(w, store.ErrNotFound, "remediation plan not found")
		return
	}
	plan.Status = "approved"
	if err := h.remediations.UpsertRemediationPlan(r.Context(), plan); err != nil {
		h.writeStoreError(w, err, "failed to approve remediation plan")
		return
	}
	if h.audit != nil {
		if err := h.audit.AppendAuditEntry(r.Context(), domain.AuditEntry{ID: newID("audit"), WorkspaceID: plan.WorkspaceID, Action: "remediation_plan_approved", Actor: "api", TargetType: "remediation_plan", TargetID: plan.ID, Detail: map[string]interface{}{"status": plan.Status}, CreatedAt: time.Now().UTC()}); err != nil {
			slog.Error("failed to write audit entry", "action", "remediation_plan_approved", "error", err)
		}
	}
	writeJSON(w, http.StatusOK, plan)
}

// RegisterAdapter handles POST /v1/adapters/register. This endpoint is a
// placeholder for future runtime adapter registration and returns 202 Accepted.
func (h *Handler) RegisterAdapter(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending", "message": "runtime adapter registration is not implemented yet"})
}

// ListPolicies handles GET /v1/policies. It returns all configured policies.
func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	policies, err := h.policies.ListPolicies(r.Context())
	if err != nil {
		h.writeStoreError(w, err, "failed to list policies")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": policies})
}

// HealthCheck handles GET /health. It returns server status, adapter health,
// and the count of dropped events on the event bus.
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "generated_at": time.Now().UTC(), "adapters": h.adapterHealth(r), "events_dropped": h.droppedEvents()})
}

// QueueForecast handles GET /v1/queues/{queue_id}/forecast. It returns queue
// depth predictions using Holt-Winters exponential smoothing.
func (h *Handler) QueueForecast(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}

	horizon := 4 * time.Hour
	if hs := r.URL.Query().Get("horizon"); hs != "" {
		if d, err := time.ParseDuration(hs); err == nil && d > 0 {
			horizon = d
		}
	}
	threshold := 0.0
	if ts := r.URL.Query().Get("threshold"); ts != "" {
		if v, err := strconv.ParseFloat(ts, 64); err == nil && v > 0 {
			threshold = v
		}
	}

	if h.metrics == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics store not available")
		return
	}

	end := time.Now().UTC()
	start := end.Add(-24 * time.Hour)
	dataPoints := h.metrics.Query(queueID, start, end, 5*time.Minute)

	if len(dataPoints) < 3 {
		writeError(w, http.StatusUnprocessableEntity, "insufficient historical data for forecasting")
		return
	}

	depths := make([]float64, len(dataPoints))
	timestamps := make([]time.Time, len(dataPoints))
	for i, dp := range dataPoints {
		depths[i] = dp.BacklogDepthAvg
		timestamps[i] = dp.Timestamp
	}

	result, err := forecast.ForecastQueue(queueID, depths, timestamps, horizon, threshold)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("forecast failed: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// Metrics handles GET /metrics. It returns Prometheus-compatible metrics
// including queue, incident, worker counts, and dropped event totals.
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var queueCount, incidentCount, workerCount int
	var eventsDropped int64

	if h.queues != nil {
		if queues, err := h.queues.ListQueues(ctx, domain.QueueFilters{}); err == nil {
			queueCount = len(queues)
		}
	}
	if h.incidents != nil {
		if incidents, err := h.incidents.ListIncidents(ctx, domain.IncidentFilters{}); err == nil {
			incidentCount = len(incidents)
		}
	}
	if h.workers != nil {
		if workers, err := h.workers.ListWorkers(ctx, domain.WorkerFilters{}); err == nil {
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

func (h *Handler) droppedEvents() int64 {
	if h.bus == nil {
		return 0
	}
	return h.bus.Dropped()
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

// QueueMetrics handles GET /v1/queues/{queue_id}/metrics. It returns
// historical time-series data for the queue with configurable range and resolution.
func (h *Handler) QueueMetrics(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}
	if h.metrics == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}

	rangeStr := r.URL.Query().Get("range")
	resolutionStr := r.URL.Query().Get("resolution")

	duration := 24 * time.Hour
	if rangeStr != "" {
		if d, err := time.ParseDuration(rangeStr); err == nil && d > 0 {
			duration = d
		}
	}

	resolution := 5 * time.Minute
	if resolutionStr != "" {
		if d, err := time.ParseDuration(resolutionStr); err == nil && d > 0 {
			resolution = d
		}
	}

	end := time.Now().UTC()
	start := end.Add(-duration)

	data := h.metrics.Query(queueID, start, end, resolution)
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	buf, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to encode response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	if _, err := w.Write(buf); err != nil {
		slog.Error("failed to write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, domain.ErrorResponse{Code: status, Message: message, Details: http.StatusText(status)})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	limitedBody := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(limitedBody)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func (h *Handler) writeStoreError(w http.ResponseWriter, err error, fallback string) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, fallback)
		return
	}
	if err == nil {
		writeError(w, http.StatusNotFound, fallback)
		return
	}
	slog.Error("internal store error", "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func (h *Handler) adapterHealth(r *http.Request) map[string]adapter.HealthStatus {
	if h.adapters == nil {
		return map[string]adapter.HealthStatus{}
	}
	return h.adapters.HealthAll(r.Context())
}

func parsePagination(r *http.Request) (int, int, error) {
	limit, err := parseOptionalInt(r.URL.Query().Get("limit"))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid limit: %w", err)
	}
	offset, err := parseOptionalInt(r.URL.Query().Get("offset"))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid offset: %w", err)
	}
	return limit, offset, nil
}

func parseOptionalInt(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if parsed < 0 {
		return 0, fmt.Errorf("must be >= 0")
	}
	const maxLimit = 1000
	if parsed > maxLimit {
		return maxLimit, nil
	}
	return parsed, nil
}

func (h *Handler) findAttemptsByJob(ctx context.Context, jobID string) ([]domain.Attempt, error) {
	return h.attempts.ListAttempts(ctx, domain.JobFilters{JobID: jobID})
}

func (h *Handler) findOwner(ctx context.Context, ownerID string) (domain.Owner, bool, error) {
	owner, err := h.owners.GetOwner(ctx, ownerID)
	if err != nil {
		return domain.Owner{}, false, nil
	}
	return owner, true, nil
}

func (h *Handler) findRemediationPlan(ctx context.Context, planID string) (domain.RemediationPlan, bool, error) {
	plans, err := h.remediations.ListRemediationPlans(ctx)
	if err != nil {
		return domain.RemediationPlan{}, false, err
	}
	for _, plan := range plans {
		if plan.ID == planID {
			return plan, true, nil
		}
	}
	return domain.RemediationPlan{}, false, nil
}

func (h *Handler) findRemediationPlans(ctx context.Context, incidentID string) ([]domain.RemediationPlan, error) {
	plans, err := h.remediations.ListRemediationPlans(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]domain.RemediationPlan, 0)
	for _, plan := range plans {
		if plan.IncidentID == incidentID {
			items = append(items, plan)
		}
	}
	return items, nil
}

func (h *Handler) findAuditEntries(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error) {
	entries, err := h.audit.ListAuditEntries(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]domain.AuditEntry, 0)
	for _, entry := range entries {
		if targetType != "" && entry.TargetType != targetType {
			continue
		}
		if targetID != "" && entry.TargetID != targetID {
			continue
		}
		items = append(items, entry)
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func expectedEffect(action string) string {
	switch strings.ToLower(action) {
	case "pause_queue":
		return "Stops new work intake and reduces retry amplification"
	case "scale_worker_pool":
		return "Increases worker capacity to improve drain speed"
	case "resume_queue":
		return "Resumes normal queue processing"
	case "restart_worker_pool":
		return "Refreshes workers to clear stuck or unhealthy processes"
	default:
		return "Applies the requested remediation action"
	}
}

func rollbackAction(action, target string, params map[string]interface{}) string {
	switch strings.ToLower(action) {
	case "pause_queue":
		return fmt.Sprintf("resume queue %s", target)
	case "resume_queue":
		return fmt.Sprintf("pause queue %s", target)
	case "scale_worker_pool":
		if previous, ok := params["previous_capacity"]; ok {
			return fmt.Sprintf("scale worker pool %s to %v", target, previous)
		}
		return fmt.Sprintf("restore worker pool %s to previous capacity", target)
	case "restart_worker_pool":
		return fmt.Sprintf("restart worker pool %s again if rollback is required", target)
	default:
		return fmt.Sprintf("rollback %s for %s", action, target)
	}
}

func newID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buffer))
}

// allowedActionParams defines the valid parameter keys per remediation action type.
var allowedActionParams = map[string]map[string]struct{}{
	"pause_queue":         {"reason": {}, "duration": {}},
	"resume_queue":        {"reason": {}},
	"scale_worker_pool":   {"desired_capacity": {}, "previous_capacity": {}, "reason": {}},
	"restart_worker_pool": {"rolling": {}, "reason": {}},
}

func validateActionParams(actionType string, params map[string]interface{}) error {
	normalized := strings.ToLower(actionType)
	allowed, known := allowedActionParams[normalized]
	if !known {
		return fmt.Errorf("unknown remediation action type: %s", actionType)
	}
	for key := range params {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("unknown parameter %q for action %q", key, actionType)
		}
	}
	return nil
}

// ListIncidentClusters handles GET /v1/incidents/clusters.
func (h *Handler) ListIncidentClusters(w http.ResponseWriter, r *http.Request) {
	if h.clusterEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	_ = h.clusterEngine.RebuildClusters(r.Context())
	clusters := h.clusterEngine.ListClusters()
	writeJSON(w, http.StatusOK, map[string]any{"data": clusters})
}

// IncidentAction handles POST /v1/incidents/{incident_id}/action for feedback loop.
func (h *Handler) IncidentAction(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}

	var req struct {
		Action    string `json:"action"`
		Actor     string `json:"actor"`
		Suppress  bool   `json:"suppress"`
		ExpiresIn string `json:"expires_in"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Action == "" {
		writeError(w, http.StatusBadRequest, "action is required (dismiss, acknowledge, resolve)")
		return
	}

	incident, err := h.incidents.GetIncident(r.Context(), incidentID)
	if err != nil {
		h.writeStoreError(w, err, "incident not found")
		return
	}

	switch req.Action {
	case "dismiss":
		incident.Status = domain.IncidentStatusResolved
	case "acknowledge":
		incident.Status = domain.IncidentStatusInvestigating
	case "resolve":
		incident.Status = domain.IncidentStatusResolved
		incident.ResolvedAt = time.Now().UTC()
	default:
		writeError(w, http.StatusBadRequest, "action must be dismiss, acknowledge, or resolve")
		return
	}

	if err := h.incidents.UpsertIncident(r.Context(), incident); err != nil {
		h.writeStoreError(w, err, "failed to update incident")
		return
	}

	if req.Suppress && h.clusterEngine != nil && incident.Fingerprint != "" {
		var expiresAt time.Time
		if req.ExpiresIn != "" {
			if d, err := time.ParseDuration(req.ExpiresIn); err == nil {
				expiresAt = time.Now().Add(d)
			}
		}
		h.clusterEngine.AddSuppression(domain.SuppressionRule{
			ID:          newID("supp"),
			Fingerprint: incident.Fingerprint,
			Action:      req.Action,
			CreatedBy:   req.Actor,
			ExpiresAt:   expiresAt,
			CreatedAt:   time.Now().UTC(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": incident})
}

// CreateDeployment handles POST /v1/deployments for ingesting deployment events.
func (h *Handler) CreateDeployment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Service     string `json:"service"`
		SHA         string `json:"sha"`
		Environment string `json:"environment"`
		Source      string `json:"source"`
		Status      string `json:"status"`
		Actor       string `json:"actor"`
		Description string `json:"description"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Service == "" {
		writeError(w, http.StatusBadRequest, "service is required")
		return
	}
	if req.SHA == "" {
		writeError(w, http.StatusBadRequest, "sha is required")
		return
	}

	deploy := domain.Deployment{
		ID:          newID("deploy"),
		WorkspaceID: req.WorkspaceID,
		Service:     req.Service,
		SHA:         req.SHA,
		Environment: req.Environment,
		DeployedAt:  time.Now().UTC(),
		Source:      req.Source,
		Status:      req.Status,
		Actor:       req.Actor,
		Description: req.Description,
	}

	if err := h.deployments.UpsertDeployment(r.Context(), deploy); err != nil {
		h.writeStoreError(w, err, "failed to store deployment")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"data": deploy})
}

// ListDeployments handles GET /v1/deployments.
func (h *Handler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	deploys, err := h.deployments.ListDeployments(r.Context())
	if err != nil {
		h.writeStoreError(w, err, "failed to list deployments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": deploys})
}

// GetIncidentCorrelations handles GET /v1/incidents/{incident_id}/correlations.
func (h *Handler) GetIncidentCorrelations(w http.ResponseWriter, r *http.Request) {
	incidentID := chi.URLParam(r, "incident_id")
	if incidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	if h.changeCorrelator == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	correlations, err := h.changeCorrelator.CorrelateIncident(r.Context(), incidentID)
	if err != nil {
		h.writeStoreError(w, err, "failed to compute correlations")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": correlations})
}

// ListSLOs handles GET /v1/slos.
func (h *Handler) ListSLOs(w http.ResponseWriter, r *http.Request) {
	if h.sloStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	slos, err := h.sloStore.ListSLOs(r.Context())
	if err != nil {
		h.writeStoreError(w, err, "failed to list SLOs")
		return
	}

	type sloWithStatus struct {
		domain.SLO
		SLI    *domain.SLI         `json:"sli,omitempty"`
		Budget *domain.ErrorBudget `json:"budget,omitempty"`
	}

	results := make([]sloWithStatus, 0, len(slos))
	for _, s := range slos {
		item := sloWithStatus{SLO: s}
		if h.sloComputer != nil {
			if sli, ok := h.sloComputer.GetSLI(s.ID); ok {
				item.SLI = &sli
			}
			if budget, ok := h.sloComputer.GetErrorBudget(s.ID); ok {
				item.Budget = &budget
			}
		}
		results = append(results, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": results})
}

// CreateSLO handles POST /v1/slos.
func (h *Handler) CreateSLO(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	var req domain.SLO
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.QueueID == "" || req.Metric == "" {
		writeError(w, http.StatusBadRequest, "name, queue_id, and metric are required")
		return
	}
	if req.ID == "" {
		req.ID = newID("slo")
	}
	req.CreatedAt = time.Now().UTC()
	req.UpdatedAt = req.CreatedAt
	if req.Window == "" {
		req.Window = "7d"
	}

	if err := h.sloStore.UpsertSLO(r.Context(), req); err != nil {
		h.writeStoreError(w, err, "failed to create SLO")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": req})
}

// GetSLO handles GET /v1/slos/{slo_id}.
func (h *Handler) GetSLO(w http.ResponseWriter, r *http.Request) {
	sloID := chi.URLParam(r, "slo_id")
	if sloID == "" {
		writeError(w, http.StatusBadRequest, "slo_id is required")
		return
	}
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	s, err := h.sloStore.GetSLO(r.Context(), sloID)
	if err != nil {
		h.writeStoreError(w, err, "SLO not found")
		return
	}
	response := map[string]any{"data": s}
	if h.sloComputer != nil {
		if sli, ok := h.sloComputer.GetSLI(sloID); ok {
			response["sli"] = sli
		}
		if budget, ok := h.sloComputer.GetErrorBudget(sloID); ok {
			response["budget"] = budget
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// DeleteSLO handles DELETE /v1/slos/{slo_id}.
func (h *Handler) DeleteSLO(w http.ResponseWriter, r *http.Request) {
	sloID := chi.URLParam(r, "slo_id")
	if sloID == "" {
		writeError(w, http.StatusBadRequest, "slo_id is required")
		return
	}
	if h.sloStore == nil {
		writeError(w, http.StatusServiceUnavailable, "SLO store not configured")
		return
	}
	if err := h.sloStore.DeleteSLO(r.Context(), sloID); err != nil {
		h.writeStoreError(w, err, "failed to delete SLO")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

// GetSnapshot handles GET /v1/snapshot?at=<timestamp>.
func (h *Handler) GetSnapshot(w http.ResponseWriter, r *http.Request) {
	if h.replayEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "event replay not available")
		return
	}

	atStr := r.URL.Query().Get("at")
	if atStr == "" {
		writeError(w, http.StatusBadRequest, "at parameter is required (RFC3339 timestamp)")
		return
	}
	at, err := time.Parse(time.RFC3339, atStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid timestamp format, use RFC3339")
		return
	}

	snapshot, err := h.replayEngine.SnapshotAt(r.Context(), at)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("replay failed: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": snapshot})
}

// GetSnapshotDiff handles GET /v1/snapshot/diff?from=<t1>&to=<t2>.
func (h *Handler) GetSnapshotDiff(w http.ResponseWriter, r *http.Request) {
	if h.replayEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "event replay not available")
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	if fromStr == "" || toStr == "" {
		writeError(w, http.StatusBadRequest, "from and to parameters are required (RFC3339)")
		return
	}

	from, err := time.Parse(time.RFC3339, fromStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid from timestamp")
		return
	}
	to, err := time.Parse(time.RFC3339, toStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid to timestamp")
		return
	}

	diff, err := h.replayEngine.DiffBetween(r.Context(), from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("diff failed: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": diff})
}

// GetCostQueues handles GET /v1/cost/queues.
func (h *Handler) GetCostQueues(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	_ = h.costEngine.ComputeAll(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListQueueCosts()})
}

// GetCostOwners handles GET /v1/cost/owners.
func (h *Handler) GetCostOwners(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListOwnerCosts()})
}

// GetCostAnomalies handles GET /v1/cost/anomalies.
func (h *Handler) GetCostAnomalies(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.costEngine.ListAnomalies()})
}

// ListFederationClusters handles GET /v1/federation/clusters.
func (h *Handler) ListFederationClusters(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.federationHub.ListClusters()})
}

// RegisterFederationCluster handles POST /v1/federation/clusters.
func (h *Handler) RegisterFederationCluster(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var req federation.ClusterInfo
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ID == "" {
		req.ID = newID("cluster")
	}
	if err := h.federationHub.RegisterCluster(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": req})
}

// PushFederationSnapshot handles POST /v1/federation/snapshots.
func (h *Handler) PushFederationSnapshot(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var snap federation.ClusterSnapshot
	if err := readJSON(r, &snap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if snap.ClusterID == "" {
		writeError(w, http.StatusBadRequest, "cluster_id is required")
		return
	}
	if err := h.federationHub.PushSnapshot(snap); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "accepted"})
}

// FederationHeartbeat handles POST /v1/federation/heartbeat.
func (h *Handler) FederationHeartbeat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.federationHub == nil {
		writeError(w, http.StatusServiceUnavailable, "federation not enabled")
		return
	}
	var req struct {
		ClusterID string `json:"cluster_id"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.federationHub.Heartbeat(req.ClusterID); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// GetFederationGlobalHealth handles GET /v1/federation/health.
func (h *Handler) GetFederationGlobalHealth(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.federationHub.GlobalHealth()})
}

// GetFederationIncidents handles GET /v1/federation/incidents.
func (h *Handler) GetFederationIncidents(w http.ResponseWriter, r *http.Request) {
	if h.federationHub == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.federationHub.AggregatedIncidents()})
}

// QueryNLQ handles POST /v1/query for natural language queries.
func (h *Handler) QueryNLQ(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.queryParser == nil {
		writeError(w, http.StatusServiceUnavailable, "query parser not available")
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Query == "" {
		writeError(w, http.StatusBadRequest, "query is required")
		return
	}
	result, err := h.queryParser.Parse(r.Context(), req.Query)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("query failed: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// QuerySuggestions handles GET /v1/query/suggestions.
func (h *Handler) QuerySuggestions(w http.ResponseWriter, r *http.Request) {
	if h.queryParser == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []string{}})
		return
	}
	prefix := r.URL.Query().Get("q")
	suggestions := h.queryParser.Suggestions(prefix)
	writeJSON(w, http.StatusOK, map[string]any{"data": suggestions})
}
