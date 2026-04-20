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
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/chatops"
	"github.com/workergraph/workergraph/internal/detect"
	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/federation"
	"github.com/workergraph/workergraph/internal/finops"
	"github.com/workergraph/workergraph/internal/graph"
	"github.com/workergraph/workergraph/internal/metrics"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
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
		slog.Error("workspace creation failed", "error", err, "name", req.Name)
		writeError(w, http.StatusConflict, "workspace creation failed")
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

	// Validate workspace ownership when RBAC is active
	if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil {
		if apiKey.WorkspaceID != "" && apiKey.WorkspaceID != wsID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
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
		slog.Error("invitation creation failed", "error", err, "workspace_id", wsID)
		writeError(w, http.StatusInternalServerError, "failed to create invitation")
		return
	}
	writeJSON(w, http.StatusCreated, inv)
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
	ctx, cancel := storeCtx(r)
	defer cancel()
	resp, err := h.graph.QueryGraph(ctx, query)
	if err != nil {
		h.writeStoreError(w, err, "failed to execute graph query")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": resp})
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

	// Validate workspace ownership when RBAC is active
	if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil && req.WorkspaceID != "" {
		if apiKey.WorkspaceID != "" && apiKey.WorkspaceID != req.WorkspaceID {
			writeError(w, http.StatusForbidden, "access denied: workspace mismatch")
			return
		}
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

	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.deployments.UpsertDeployment(ctx, deploy); err != nil {
		h.writeStoreError(w, err, "failed to store deployment")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"data": deploy})
}

// ListDeployments handles GET /v1/deployments.
func (h *Handler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := storeCtx(r)
	defer cancel()
	deploys, err := h.deployments.ListDeployments(ctx)
	if err != nil {
		h.writeStoreError(w, err, "failed to list deployments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": deploys})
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
		slog.Error("replay failed", "error", err, "at", atStr)
		writeError(w, http.StatusInternalServerError, "replay failed")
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
		slog.Error("diff failed", "error", err, "from", fromStr, "to", toStr)
		writeError(w, http.StatusInternalServerError, "diff failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": diff})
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
		slog.Error("query failed", "error", err, "query", req.Query)
		writeError(w, http.StatusInternalServerError, "query processing failed")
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

func (h *Handler) droppedEvents() int64 {
	if h.bus == nil {
		return 0
	}
	return h.bus.Dropped()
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

func newID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buffer))
}

const storeTimeout = 15 * time.Second

// storeCtx returns a context with a 15-second timeout for store operations.
func storeCtx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), storeTimeout)
}
