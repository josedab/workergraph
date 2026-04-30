// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

// mockRemEngine is a test double for RemediationEngine.
type mockRemEngine struct {
	executeErr error
	approveErr error
}

func (m *mockRemEngine) ExecutePlan(_ context.Context, _ domain.RemediationPlan, _ bool) error {
	return m.executeErr
}
func (m *mockRemEngine) ApprovePlan(_ context.Context, _, _ string) error {
	return m.approveErr
}

func TestDispatchPlainStrings(t *testing.T) {
	server := newTestServer(t)

	t.Run("snapshot command", func(t *testing.T) {
		resp, err := server.dispatch(context.Background(), "snapshot")
		if err != nil {
			t.Fatalf("dispatch: %v", err)
		}
		if resp["server"] != "workergraph-mcp" {
			t.Errorf("unexpected response: %+v", resp)
		}
	})

	t.Run("status command", func(t *testing.T) {
		resp, err := server.dispatch(context.Background(), "status")
		if err != nil {
			t.Fatalf("dispatch: %v", err)
		}
		if resp["server"] != "workergraph-mcp" {
			t.Errorf("unexpected response: %+v", resp)
		}
	})

	t.Run("unknown string", func(t *testing.T) {
		resp, err := server.dispatch(context.Background(), "unknown-command")
		if err != nil {
			t.Fatalf("dispatch: %v", err)
		}
		if resp["server"] != "workergraph-mcp" {
			t.Errorf("unexpected response: %+v", resp)
		}
	})
}

func TestDispatchMalformedJSON(t *testing.T) {
	server := newTestServer(t)
	resp, err := server.dispatch(context.Background(), "{bad json")
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	// Falls through to plain string handling
	if resp["server"] != "workergraph-mcp" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestHandleToolCallMissingParams(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
	})
	if _, ok := resp["error"]; !ok {
		t.Fatalf("expected error for missing params: %+v", resp)
	}
}

func TestHandleToolCallMissingName(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{},
	})
	if _, ok := resp["error"]; !ok {
		t.Fatalf("expected error for missing name: %+v", resp)
	}
}

func TestHandleToolCallUnknownTool(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "nonexistent"},
	})
	if _, ok := resp["error"]; !ok {
		t.Fatalf("expected error for unknown tool: %+v", resp)
	}
}

func TestToolGetQueue(t *testing.T) {
	server := newTestServer(t)

	t.Run("valid ID", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "get_queue", "arguments": map[string]any{"id": "queue-1"}},
		})
		result, ok := resp["result"].(map[string]any)
		if !ok {
			t.Fatalf("expected result: %+v", resp)
		}
		sc := result["structuredContent"].(map[string]any)
		if sc["data"] == nil {
			t.Error("expected queue data")
		}
	})

	t.Run("missing ID", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "get_queue", "arguments": map[string]any{}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for missing ID: %+v", resp)
		}
	})
}

func TestToolListWorkers(t *testing.T) {
	server := newTestServer(t)

	t.Run("valid filters", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "list_workers", "arguments": map[string]any{"limit": float64(10)}},
		})
		if _, ok := resp["error"]; ok {
			t.Fatalf("unexpected error: %+v", resp)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "list_workers", "arguments": map[string]any{"status": "invalid_status"}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for invalid status: %+v", resp)
		}
	})

	t.Run("invalid technology", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "list_workers", "arguments": map[string]any{"technology": "invalid_tech"}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for invalid technology: %+v", resp)
		}
	})
}

func TestToolListIncidents(t *testing.T) {
	server := newTestServer(t)

	t.Run("valid", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "list_incidents", "arguments": map[string]any{}},
		})
		if _, ok := resp["error"]; ok {
			t.Fatalf("unexpected error: %+v", resp)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "list_incidents", "arguments": map[string]any{"status": "bad"}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for invalid status: %+v", resp)
		}
	})
}

func TestToolExecuteRemediation(t *testing.T) {
	t.Run("missing plan_id", func(t *testing.T) {
		server := newTestServer(t)
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "execute_remediation", "arguments": map[string]any{}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for missing plan_id: %+v", resp)
		}
	})

	t.Run("no remEngine", func(t *testing.T) {
		server := newTestServer(t)
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "execute_remediation", "arguments": map[string]any{"plan_id": "p1"}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error for no engine: %+v", resp)
		}
	})

	t.Run("dry_run succeeds", func(t *testing.T) {
		server := newTestServer(t)
		server.SetRemediationEngine(&mockRemEngine{})
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "execute_remediation", "arguments": map[string]any{"plan_id": "p1", "dry_run": true}},
		})
		result := resp["result"].(map[string]any)
		sc := result["structuredContent"].(map[string]any)
		if sc["status"] != "executed" {
			t.Errorf("status = %q, want executed", sc["status"])
		}
		if sc["dry_run"] != true {
			t.Error("expected dry_run = true")
		}
	})

	t.Run("engine error", func(t *testing.T) {
		server := newTestServer(t)
		server.SetRemediationEngine(&mockRemEngine{executeErr: errors.New("failed")})
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "execute_remediation", "arguments": map[string]any{"plan_id": "p1"}},
		})
		result := resp["result"].(map[string]any)
		sc := result["structuredContent"].(map[string]any)
		if sc["status"] != "failed" {
			t.Errorf("status = %q, want failed", sc["status"])
		}
	})
}

func TestToolApprovePlan(t *testing.T) {
	t.Run("missing plan_id", func(t *testing.T) {
		server := newTestServer(t)
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "approve_plan", "arguments": map[string]any{}},
		})
		if _, ok := resp["error"]; !ok {
			t.Fatalf("expected error: %+v", resp)
		}
	})

	t.Run("default approver", func(t *testing.T) {
		server := newTestServer(t)
		server.SetRemediationEngine(&mockRemEngine{})
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "approve_plan", "arguments": map[string]any{"plan_id": "p1"}},
		})
		result := resp["result"].(map[string]any)
		sc := result["structuredContent"].(map[string]any)
		if sc["approved_by"] != "mcp-user" {
			t.Errorf("approved_by = %q, want mcp-user", sc["approved_by"])
		}
	})

	t.Run("engine error", func(t *testing.T) {
		server := newTestServer(t)
		server.SetRemediationEngine(&mockRemEngine{approveErr: errors.New("denied")})
		resp := dispatchJSON(t, server, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "approve_plan", "arguments": map[string]any{"plan_id": "p1"}},
		})
		result := resp["result"].(map[string]any)
		sc := result["structuredContent"].(map[string]any)
		if sc["status"] != "failed" {
			t.Errorf("status = %q, want failed", sc["status"])
		}
	})
}

func TestIntArg(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		key  string
		want int
	}{
		{"nil args", nil, "x", 0},
		{"float64 valid", map[string]any{"x": float64(5)}, "x", 5},
		{"float64 negative", map[string]any{"x": float64(-1)}, "x", 0},
		{"float64 capped", map[string]any{"x": float64(5000)}, "x", 1000},
		{"int type", map[string]any{"x": 42}, "x", 42},
		{"int64 type", map[string]any{"x": int64(99)}, "x", 99},
		{"unknown type", map[string]any{"x": "hello"}, "x", 0},
		{"missing key", map[string]any{"y": 1}, "x", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := intArg(tt.args, tt.key)
			if got != tt.want {
				t.Errorf("intArg = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestHTTPHandler(t *testing.T) {
	store := memory.NewStore()
	server := NewServer(store, store, store, store, store, store, store)
	handler := server.HTTPHandler()

	t.Run("GET returns snapshot", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
		req.Header.Set("X-API-Key", "test-key")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
			t.Error("expected JSON content type")
		}
	})

	t.Run("POST returns snapshot", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("X-API-Key", "test-key")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", w.Code)
		}
	})

	t.Run("PUT returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/mcp", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want 405", w.Code)
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", w.Code)
		}
	})
}

func TestDispatchSnapshotMethod(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "snapshot",
	})
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("expected result: %+v", resp)
	}
	if result["server"] != "workergraph-mcp" {
		t.Errorf("unexpected server: %+v", result)
	}
}

func TestDispatchResourcesRead(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "resources/read",
	})
	if _, ok := resp["result"]; !ok {
		t.Fatalf("expected result: %+v", resp)
	}
}

func TestToolListQueuesInvalidStatus(t *testing.T) {
	server := newTestServer(t)
	resp := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "list_queues", "arguments": map[string]any{"status": "bad_status"}},
	})
	if _, ok := resp["error"]; !ok {
		t.Fatalf("expected error for invalid status: %+v", resp)
	}
}

// Helper to marshal and dispatch JSON for the extended tests
func dispatchJSONExtended(t *testing.T, server *Server, payload map[string]any) map[string]any {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	resp, err := server.dispatch(context.Background(), string(body))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	return resp
}
