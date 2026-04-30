// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package mcp implements the Model Context Protocol server for AI assistant integration.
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

	"github.com/workergraph/workergraph/internal/auth"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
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
	keyStore    *auth.KeyStore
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
func NewServer(queues store.QueueStore, jobs store.JobStore, attempts store.AttemptStore, workers store.WorkerStore, incidents store.IncidentStore, policies store.PolicyStore, owners store.OwnerStore, keyStore ...*auth.KeyStore) *Server {
	s := &Server{queues: queues, jobs: jobs, attempts: attempts, workers: workers, incidents: incidents, policies: policies, owners: owners}
	if len(keyStore) > 0 {
		s.keyStore = keyStore[0]
	}
	return s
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

// hasAuth checks whether the request carries valid authentication credentials
// (via X-API-Key header or Authorization: Bearer token).
func (s *Server) hasAuth(r *http.Request) bool {
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		if s.keyStore != nil {
			if _, err := s.keyStore.ValidateKey(r.Context(), apiKey); err != nil {
				return false
			}
		}
		return true
	}
	if token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); token != "" && token != r.Header.Get("Authorization") {
		// Validate Bearer tokens against the key store when available
		if s.keyStore != nil {
			if _, err := s.keyStore.ValidateKey(r.Context(), token); err != nil {
				return false
			}
		}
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

		// Extract workspace scope from authenticated API key (handles both
		// X-API-Key and Bearer token via shared middleware context).
		var wsID string
		if apiKey := apimiddleware.GetAPIKey(r.Context()); apiKey != nil {
			wsID = apiKey.WorkspaceID
		}

		payload, err := s.snapshot(r.Context(), wsID)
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
			payload, err := s.snapshot(ctx, "")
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
		return s.snapshot(ctx, "")
	}
	return map[string]any{"server": "workergraph-mcp", "commands": []string{"snapshot", "status"}, "time": time.Now().UTC()}, nil
}

func rpcResult(id any, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcError(id any, code int, message string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}}
}

// snapshotLimit caps the number of items returned in a full snapshot
// to prevent unbounded data dumps.
const snapshotLimit = 500

func (s *Server) snapshot(ctx context.Context, workspaceID string) (map[string]any, error) {
	queues, err := s.queues.ListQueues(ctx, domain.QueueFilters{Limit: snapshotLimit, WorkspaceID: workspaceID})
	if err != nil {
		return nil, err
	}
	jobs, err := s.jobs.ListJobs(ctx, domain.JobFilters{Limit: snapshotLimit, WorkspaceID: workspaceID})
	if err != nil {
		return nil, err
	}
	attempts, err := s.attempts.ListAttempts(ctx, domain.JobFilters{Limit: snapshotLimit, WorkspaceID: workspaceID})
	if err != nil {
		return nil, err
	}
	workers, err := s.workers.ListWorkers(ctx, domain.WorkerFilters{Limit: snapshotLimit, WorkspaceID: workspaceID})
	if err != nil {
		return nil, err
	}
	incidents, err := s.incidents.ListIncidents(ctx, domain.IncidentFilters{Limit: snapshotLimit, WorkspaceID: workspaceID})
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
