// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package mcp

import (
	"context"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func newToolsTestServer(t *testing.T) *Server {
	t.Helper()
	ms := memory.NewStore()
	ms.UpsertQueue(context.Background(), domain.Queue{ID: "q1", Name: "test-queue", WorkspaceID: "ws-1"})
	ms.UpsertWorker(context.Background(), domain.Worker{ID: "w1", PoolID: "pool-1", WorkspaceID: "ws-1"})
	ms.UpsertIncident(context.Background(), domain.Incident{ID: "inc-1", WorkspaceID: "ws-1"})
	return NewServer(ms, ms, ms, ms, ms, ms, ms)
}

func TestToolsList_ReturnsAllTools(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)
	tools := s.toolsList()
	if len(tools) != 10 {
		t.Errorf("expected 10 tools, got %d", len(tools))
	}

	// Verify each tool has required fields
	for _, tool := range tools {
		name, ok := tool["name"].(string)
		if !ok || name == "" {
			t.Errorf("tool missing name: %+v", tool)
		}
		desc, ok := tool["description"].(string)
		if !ok || desc == "" {
			t.Errorf("tool %q missing description", name)
		}
		schema, ok := tool["inputSchema"].(map[string]any)
		if !ok || schema == nil {
			t.Errorf("tool %q missing inputSchema", name)
		}
		if schema["type"] != "object" {
			t.Errorf("tool %q inputSchema type is not 'object'", name)
		}
	}
}

func TestToolsList_ContainsExpectedNames(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)
	tools := s.toolsList()

	expected := map[string]bool{
		"snapshot": false, "list_queues": false, "get_queue": false,
		"list_workers": false, "list_incidents": false, "execute_remediation": false,
		"approve_plan": false, "trace_transaction": false, "list_traces": false,
		"replay_incident": false,
	}
	for _, tool := range tools {
		name := tool["name"].(string)
		if _, ok := expected[name]; ok {
			expected[name] = true
		}
	}
	for name, found := range expected {
		if !found {
			t.Errorf("expected tool %q not found", name)
		}
	}
}

func TestHandleToolCall_ListQueues_WithPagination(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "list_queues",
			"arguments": map[string]any{"limit": float64(10), "offset": float64(0)},
		},
	}

	result, err := s.handleToolCall(context.Background(), "req-1", request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	// Should have result, not error
	if _, ok := result["error"]; ok {
		t.Errorf("unexpected error in result: %v", result["error"])
	}
}

func TestHandleToolCall_ExecuteRemediation_NoEngine(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "execute_remediation",
			"arguments": map[string]any{"plan_id": "plan-1"},
		},
	}

	result, err := s.handleToolCall(context.Background(), "req-1", request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should return error because remEngine is nil
	errObj, ok := result["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error object in response")
	}
	if code, _ := errObj["code"].(int); code != -32603 {
		t.Errorf("expected error code -32603, got %v", errObj["code"])
	}
}

func TestHandleToolCall_ExecuteRemediation_MissingPlanID(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "execute_remediation",
			"arguments": map[string]any{},
		},
	}

	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, ok := result["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error for missing plan_id")
	}
	if code, _ := errObj["code"].(int); code != -32602 {
		t.Errorf("expected -32602, got %v", errObj["code"])
	}
}

func TestHandleToolCall_ReplayIncident_NoProvider(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "replay_incident",
			"arguments": map[string]any{"incident_id": "inc-1"},
		},
	}

	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error when replay provider is nil")
	}
}

func TestHandleToolCall_TraceTransaction_NoAssembler(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "trace_transaction",
			"arguments": map[string]any{"correlation_id": "corr-1"},
		},
	}

	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error when trace assembler is nil")
	}
}

func TestHandleToolCall_UnknownTool(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name": "nonexistent_tool",
		},
	}

	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, ok := result["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error for unknown tool")
	}
	if code, _ := errObj["code"].(int); code != -32601 {
		t.Errorf("expected -32601, got %v", errObj["code"])
	}
}

func TestHandleToolCall_MissingParams(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	result, _ := s.handleToolCall(context.Background(), "req-1", map[string]any{})
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing params")
	}
}

func TestHandleToolCall_MissingName(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{},
	}
	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestStringArg_EdgeCases(t *testing.T) {
	t.Parallel()
	// nil arguments
	if got := stringArg(nil, "key"); got != "" {
		t.Errorf("expected empty for nil, got %q", got)
	}
	// missing key
	if got := stringArg(map[string]any{"other": "val"}, "key"); got != "" {
		t.Errorf("expected empty for missing key, got %q", got)
	}
	// non-string value
	if got := stringArg(map[string]any{"key": 42}, "key"); got != "" {
		t.Errorf("expected empty for non-string, got %q", got)
	}
	// valid
	if got := stringArg(map[string]any{"key": "value"}, "key"); got != "value" {
		t.Errorf("expected 'value', got %q", got)
	}
}

func TestIntArg_EdgeCases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		args     map[string]any
		key      string
		expected int
	}{
		{"nil args", nil, "key", 0},
		{"missing key", map[string]any{}, "key", 0},
		{"float64 value", map[string]any{"key": float64(42)}, "key", 42},
		{"float32 value", map[string]any{"key": float32(10)}, "key", 10},
		{"int value", map[string]any{"key": int(5)}, "key", 5},
		{"int32 value", map[string]any{"key": int32(7)}, "key", 7},
		{"int64 value", map[string]any{"key": int64(9)}, "key", 9},
		{"negative float64", map[string]any{"key": float64(-5)}, "key", 0},
		{"negative float32", map[string]any{"key": float32(-5)}, "key", 0},
		{"over max float64", map[string]any{"key": float64(2000)}, "key", maxIntArg},
		{"over max float32", map[string]any{"key": float32(2000)}, "key", maxIntArg},
		{"string value", map[string]any{"key": "not-a-number"}, "key", 0},
		{"bool value", map[string]any{"key": true}, "key", 0},
		{"zero float64", map[string]any{"key": float64(0)}, "key", 0},
		{"negative int", map[string]any{"key": -3}, "key", 0}, // int type clamps negative to 0
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := intArg(tt.args, tt.key)
			if got != tt.expected {
				t.Errorf("intArg(%v, %q) = %d, want %d", tt.args, tt.key, got, tt.expected)
			}
		})
	}
}

func TestHandleToolCall_GetQueue_MissingID(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "get_queue",
			"arguments": map[string]any{},
		},
	}
	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestHandleToolCall_ApprovePlan_MissingPlanID(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "approve_plan",
			"arguments": map[string]any{},
		},
	}
	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing plan_id")
	}
}

func TestHandleToolCall_TraceTransaction_MissingCorrelationID(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "trace_transaction",
			"arguments": map[string]any{},
		},
	}
	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing correlation_id")
	}
}

func TestHandleToolCall_ReplayIncident_MissingIncidentID(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name":      "replay_incident",
			"arguments": map[string]any{},
		},
	}
	result, _ := s.handleToolCall(context.Background(), "req-1", request)
	errObj, _ := result["error"].(map[string]any)
	if errObj == nil {
		t.Fatal("expected error for missing incident_id")
	}
}

func TestHandleToolCall_Snapshot(t *testing.T) {
	t.Parallel()
	s := newToolsTestServer(t)

	request := map[string]any{
		"params": map[string]any{
			"name": "snapshot",
		},
	}
	result, err := s.handleToolCall(context.Background(), "req-1", request)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := result["error"]; ok {
		t.Errorf("unexpected error: %v", result["error"])
	}
}
