package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Server exposes WorkerGraph functionality as an MCP tool server.
type Server struct {
	queues      store.QueueStore
	jobs        store.JobStore
	attempts    store.AttemptStore
	workers     store.WorkerStore
	incidents   store.IncidentStore
	policies    store.PolicyStore
	owners      store.OwnerStore
	remEngine   RemediationEngine
	traceAsm    TraceAssembler
	replayProv  ReplayProvider
}

// RemediationEngine is an interface for the remediation engine used by MCP.
type RemediationEngine interface {
	ExecutePlan(ctx context.Context, plan domain.RemediationPlan, dryRun bool) error
	ApprovePlan(ctx context.Context, planID, approver string) error
}

// TraceAssembler is an interface for transaction trace assembly used by MCP.
type TraceAssembler interface {
	AssembleTrace(ctx context.Context, correlationID string) (any, error)
	ListTraces(ctx context.Context, limit int) ([]string, error)
}

// ReplayProvider is an interface for time-travel replay used by MCP.
type ReplayProvider interface {
	ReplayIncident(ctx context.Context, incidentID string, window time.Duration) (any, error)
}

// NewServer creates a new MCP Server backed by the provided stores.
func NewServer(queues store.QueueStore, jobs store.JobStore, attempts store.AttemptStore, workers store.WorkerStore, incidents store.IncidentStore, policies store.PolicyStore, owners store.OwnerStore) *Server {
	return &Server{queues: queues, jobs: jobs, attempts: attempts, workers: workers, incidents: incidents, policies: policies, owners: owners}
}

// SetRemediationEngine sets the remediation engine for MCP tool calls.
func (s *Server) SetRemediationEngine(engine RemediationEngine) {
	s.remEngine = engine
}

// SetTraceAssembler sets the trace assembler for MCP tool calls.
func (s *Server) SetTraceAssembler(asm TraceAssembler) {
	s.traceAsm = asm
}

// SetReplayProvider sets the replay provider for MCP tool calls.
func (s *Server) SetReplayProvider(rp ReplayProvider) {
	s.replayProv = rp
}

// maxRequestBodySize limits the size of incoming MCP HTTP request bodies.
const maxRequestBodySize = 1 << 20 // 1 MB

// hasAuth checks whether the request carries authentication credentials
// (via X-API-Key header or Authorization: Bearer token).
func (s *Server) hasAuth(r *http.Request) bool {
	if r.Header.Get("X-API-Key") != "" {
		return true
	}
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return true
	}
	return false
}

func (s *Server) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// Defense-in-depth: reject unauthenticated requests even if
		// the outer middleware stack has auth disabled.
		if !s.hasAuth(r) {
			http.Error(w, `{"code":401,"message":"MCP endpoint requires authentication"}`, http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
		payload, err := s.snapshot(r.Context())
		if err != nil {
			slog.Error("failed to generate MCP snapshot", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			if err := json.NewEncoder(w).Encode(map[string]string{"error": "internal server error"}); err != nil {
				slog.Error("failed to encode response", "error", err)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		buf, err := json.Marshal(payload)
		if err != nil {
			slog.Error("failed to encode response", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if _, err := w.Write(buf); err != nil {
			slog.Error("failed to write response", "error", err)
		}
	})
}

func (s *Server) ServeStdio(ctx context.Context) error {
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}
			return nil
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		response, err := s.dispatch(ctx, line)
		if err != nil {
			return err
		}
		if err := encoder.Encode(response); err != nil {
			return err
		}
	}
}

func (s *Server) dispatch(ctx context.Context, line string) (map[string]any, error) {
	var request map[string]any
	if err := json.Unmarshal([]byte(line), &request); err == nil {
		method, _ := request["method"].(string)
		id := request["id"]

		switch method {
		case "initialize":
			return rpcResult(id, map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]any{"name": "workergraph-mcp", "version": "1.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			}), nil
		case "snapshot", "resources/read":
			payload, err := s.snapshot(ctx)
			if err != nil {
				return nil, err
			}
			return rpcResult(id, payload), nil
		case "tools/list":
			return rpcResult(id, map[string]any{"tools": s.toolsList()}), nil
		case "tools/call":
			return s.handleToolCall(ctx, id, request)
		}
	}
	if line == "snapshot" || line == "status" {
		return s.snapshot(ctx)
	}
	return map[string]any{"server": "workergraph-mcp", "commands": []string{"snapshot", "status"}, "time": time.Now().UTC()}, nil
}

func rpcResult(id any, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcError(id any, code int, message string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}}
}

func (s *Server) toolsList() []map[string]any {
	return []map[string]any{
		{
			"name":        "snapshot",
			"description": "Return a full read-only WorkerGraph snapshot.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "list_queues",
			"description": "List queues with optional environment, status, technology, limit, and offset filters.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"environment": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"}, "technology": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}, "offset": map[string]any{"type": "integer"}}},
		},
		{
			"name":        "get_queue",
			"description": "Fetch a single queue by id.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": map[string]any{"type": "string"}}},
		},
		{
			"name":        "list_workers",
			"description": "List workers with optional pool, status, region, technology, limit, and offset filters.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"pool_id": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"}, "region": map[string]any{"type": "string"}, "technology": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}, "offset": map[string]any{"type": "integer"}}},
		},
		{
			"name":        "list_incidents",
			"description": "List incidents with optional status, severity, queue_id, limit, and offset filters.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"status": map[string]any{"type": "string"}, "severity": map[string]any{"type": "string"}, "queue_id": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}, "offset": map[string]any{"type": "integer"}}},
		},
		{
			"name":        "execute_remediation",
			"description": "Execute a remediation plan by ID with optional dry-run mode.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"plan_id"}, "properties": map[string]any{"plan_id": map[string]any{"type": "string"}, "dry_run": map[string]any{"type": "boolean"}}},
		},
		{
			"name":        "approve_plan",
			"description": "Approve a pending remediation plan for execution.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"plan_id"}, "properties": map[string]any{"plan_id": map[string]any{"type": "string"}, "approver": map[string]any{"type": "string"}}},
		},
		{
			"name":        "trace_transaction",
			"description": "Trace a cross-queue transaction by correlation ID, showing timeline with bottleneck highlighting and critical-path analysis.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"correlation_id"}, "properties": map[string]any{"correlation_id": map[string]any{"type": "string", "description": "The correlation ID linking jobs across queues"}}},
		},
		{
			"name":        "list_traces",
			"description": "List correlation IDs of cross-queue transactions.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"limit": map[string]any{"type": "integer", "description": "Maximum number of traces to return (default 50)"}}},
		},
		{
			"name":        "replay_incident",
			"description": "Replay an incident's lifecycle events for time-travel debugging. Returns a timeline of all events related to the incident within the specified time window.",
			"inputSchema": map[string]any{"type": "object", "required": []string{"incident_id"}, "properties": map[string]any{"incident_id": map[string]any{"type": "string", "description": "The incident ID to replay"}, "window_minutes": map[string]any{"type": "integer", "description": "Time window in minutes to search for events (default 60)"}}},
		},
	}
}

func (s *Server) handleToolCall(ctx context.Context, id any, request map[string]any) (map[string]any, error) {
	params, ok := request["params"].(map[string]any)
	if !ok {
		return rpcError(id, -32602, "params must be a JSON object"), nil
	}
	name, ok := params["name"].(string)
	if !ok || name == "" {
		return rpcError(id, -32602, "params.name must be a non-empty string"), nil
	}
	arguments, _ := params["arguments"].(map[string]any)

	switch name {
	case "snapshot":
		payload, err := s.snapshot(ctx)
		if err != nil {
			return nil, err
		}
		return rpcResult(id, toolResult("Generated WorkerGraph snapshot.", payload)), nil
	case "list_queues":
		qStatus := domain.QueueStatus(stringArg(arguments, "status"))
		if !qStatus.Valid() {
			return rpcError(id, -32602, "invalid status value"), nil
		}
		qTech := domain.Technology(stringArg(arguments, "technology"))
		if !qTech.Valid() {
			return rpcError(id, -32602, "invalid technology value"), nil
		}
		queues, err := s.queues.ListQueues(ctx, domain.QueueFilters{
			Environment: stringArg(arguments, "environment"),
			Status:      qStatus,
			Technology:  qTech,
			Limit:       intArg(arguments, "limit"),
			Offset:      intArg(arguments, "offset"),
		})
		if err != nil {
			return nil, err
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Listed %d queue(s).", len(queues)), map[string]any{"data": queues, "count": len(queues)})), nil
	case "get_queue":
		queueID := stringArg(arguments, "id")
		if queueID == "" {
			return rpcError(id, -32602, "missing required argument: id"), nil
		}
		queue, err := s.queues.GetQueue(ctx, queueID)
		if err != nil {
			return nil, err
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Loaded queue %s.", queue.ID), map[string]any{"data": queue})), nil
	case "list_workers":
		wStatus := domain.WorkerStatus(stringArg(arguments, "status"))
		if !wStatus.Valid() {
			return rpcError(id, -32602, "invalid status value"), nil
		}
		wTech := domain.Technology(stringArg(arguments, "technology"))
		if !wTech.Valid() {
			return rpcError(id, -32602, "invalid technology value"), nil
		}
		workers, err := s.workers.ListWorkers(ctx, domain.WorkerFilters{
			PoolID:     stringArg(arguments, "pool_id"),
			Status:     wStatus,
			Region:     stringArg(arguments, "region"),
			Technology: wTech,
			Limit:      intArg(arguments, "limit"),
			Offset:     intArg(arguments, "offset"),
		})
		if err != nil {
			return nil, err
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Listed %d worker(s).", len(workers)), map[string]any{"data": workers, "count": len(workers)})), nil
	case "list_incidents":
		iStatus := domain.IncidentStatus(stringArg(arguments, "status"))
		if !iStatus.Valid() {
			return rpcError(id, -32602, "invalid status value"), nil
		}
		iSeverity := domain.IncidentSeverity(stringArg(arguments, "severity"))
		if !iSeverity.Valid() {
			return rpcError(id, -32602, "invalid severity value"), nil
		}
		incidents, err := s.incidents.ListIncidents(ctx, domain.IncidentFilters{
			Status:   iStatus,
			Severity: iSeverity,
			QueueID:  stringArg(arguments, "queue_id"),
			Limit:    intArg(arguments, "limit"),
			Offset:   intArg(arguments, "offset"),
		})
		if err != nil {
			return nil, err
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Listed %d incident(s).", len(incidents)), map[string]any{"data": incidents, "count": len(incidents)})), nil
	case "execute_remediation":
		planID := stringArg(arguments, "plan_id")
		if planID == "" {
			return rpcError(id, -32602, "missing required argument: plan_id"), nil
		}
		if s.remEngine == nil {
			return rpcError(id, -32603, "remediation engine not configured"), nil
		}
		dryRun := false
		if v, ok := arguments["dry_run"].(bool); ok {
			dryRun = v
		}
		plan := domain.RemediationPlan{ID: planID}
		if err := s.remEngine.ExecutePlan(ctx, plan, dryRun); err != nil {
			return rpcResult(id, toolResult("Remediation failed", map[string]any{"status": "failed", "error": "remediation execution failed"})), nil
		}
		return rpcResult(id, toolResult("Remediation plan executed successfully.", map[string]any{"status": "executed", "plan_id": planID, "dry_run": dryRun})), nil
	case "approve_plan":
		planID := stringArg(arguments, "plan_id")
		if planID == "" {
			return rpcError(id, -32602, "missing required argument: plan_id"), nil
		}
		if s.remEngine == nil {
			return rpcError(id, -32603, "remediation engine not configured"), nil
		}
		approver := stringArg(arguments, "approver")
		if approver == "" {
			approver = "mcp-user"
		}
		if err := s.remEngine.ApprovePlan(ctx, planID, approver); err != nil {
			return rpcResult(id, toolResult("Approval failed", map[string]any{"status": "failed", "error": "plan approval failed"})), nil
		}
		return rpcResult(id, toolResult("Plan approved.", map[string]any{"status": "approved", "plan_id": planID, "approved_by": approver})), nil
	case "trace_transaction":
		corrID := stringArg(arguments, "correlation_id")
		if corrID == "" {
			return rpcError(id, -32602, "missing required argument: correlation_id"), nil
		}
		if s.traceAsm == nil {
			return rpcError(id, -32603, "trace assembler not configured"), nil
		}
		txn, err := s.traceAsm.AssembleTrace(ctx, corrID)
		if err != nil {
			slog.Error("mcp: trace assembly failed", "correlation_id", corrID, "error", err)
			return rpcResult(id, toolResult("Trace assembly failed", map[string]any{"error": "trace not found"})), nil
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Traced transaction %s.", corrID), map[string]any{"data": txn})), nil
	case "list_traces":
		if s.traceAsm == nil {
			return rpcError(id, -32603, "trace assembler not configured"), nil
		}
		limit := intArg(arguments, "limit")
		if limit <= 0 {
			limit = 50
		}
		traces, err := s.traceAsm.ListTraces(ctx, limit)
		if err != nil {
			slog.Error("mcp: failed to list traces", "error", err)
			return rpcResult(id, toolResult("Failed to list traces", map[string]any{"error": "internal error"})), nil
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Found %d cross-queue transaction(s).", len(traces)), map[string]any{"data": traces, "count": len(traces)})), nil
	case "replay_incident":
		incidentID := stringArg(arguments, "incident_id")
		if incidentID == "" {
			return rpcError(id, -32602, "missing required argument: incident_id"), nil
		}
		if s.replayProv == nil {
			return rpcError(id, -32603, "replay provider not configured"), nil
		}
		windowMin := intArg(arguments, "window_minutes")
		if windowMin <= 0 {
			windowMin = 60
		}
		window := time.Duration(windowMin) * time.Minute
		result, err := s.replayProv.ReplayIncident(ctx, incidentID, window)
		if err != nil {
			slog.Error("mcp: incident replay failed", "incident_id", incidentID, "error", err)
			return rpcResult(id, toolResult("Incident replay failed", map[string]any{"error": "replay failed"})), nil
		}
		return rpcResult(id, toolResult(fmt.Sprintf("Replayed incident %s.", incidentID), map[string]any{"data": result})), nil
	default:
		return rpcError(id, -32601, fmt.Sprintf("unknown tool %q", name)), nil
	}
}

func toolResult(message string, payload map[string]any) map[string]any {
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": message}},
		"structuredContent": payload,
	}
}

func stringArg(arguments map[string]any, key string) string {
	if arguments == nil {
		return ""
	}
	value, _ := arguments[key].(string)
	return value
}

const maxIntArg = 1000

func intArg(arguments map[string]any, key string) int {
	if arguments == nil {
		return 0
	}
	value, ok := arguments[key]
	if !ok {
		return 0
	}
	var n int
	switch typed := value.(type) {
	case float64:
		if typed < 0 || typed > float64(maxIntArg) {
			if typed <= 0 {
				return 0
			}
			return maxIntArg
		}
		n = int(typed)
	case float32:
		if typed < 0 || typed > float32(maxIntArg) {
			if typed <= 0 {
				return 0
			}
			return maxIntArg
		}
		n = int(typed)
	case int:
		n = typed
	case int32:
		n = int(typed)
	case int64:
		n = int(typed)
	default:
		return 0
	}
	if n < 0 {
		return 0
	}
	if n > maxIntArg {
		return maxIntArg
	}
	return n
}

// snapshotLimit caps the number of items returned in a full snapshot
// to prevent unbounded data dumps.
const snapshotLimit = 500

func (s *Server) snapshot(ctx context.Context) (map[string]any, error) {
	queues, err := s.queues.ListQueues(ctx, domain.QueueFilters{Limit: snapshotLimit})
	if err != nil {
		return nil, err
	}
	jobs, err := s.jobs.ListJobs(ctx, domain.JobFilters{Limit: snapshotLimit})
	if err != nil {
		return nil, err
	}
	attempts, err := s.attempts.ListAttempts(ctx, domain.JobFilters{Limit: snapshotLimit})
	if err != nil {
		return nil, err
	}
	workers, err := s.workers.ListWorkers(ctx, domain.WorkerFilters{Limit: snapshotLimit})
	if err != nil {
		return nil, err
	}
	incidents, err := s.incidents.ListIncidents(ctx, domain.IncidentFilters{Limit: snapshotLimit})
	if err != nil {
		return nil, err
	}
	policies, err := s.policies.ListPolicies(ctx)
	if err != nil {
		return nil, err
	}
	owners, err := s.owners.ListOwners(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"server": "workergraph-mcp",
		"resources": map[string]any{
			"queues":    queues,
			"jobs":      jobs,
			"attempts":  attempts,
			"workers":   workers,
			"incidents": incidents,
			"policies":  policies,
			"owners":    owners,
		},
		"meta": map[string]any{
			"generated_at": time.Now().UTC(),
			"summary":      fmt.Sprintf("queues=%d jobs=%d attempts=%d workers=%d incidents=%d", len(queues), len(jobs), len(attempts), len(workers), len(incidents)),
		},
	}, nil
}
