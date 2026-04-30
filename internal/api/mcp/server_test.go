// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestDispatchInitializeResponse(t *testing.T) {
	server := newTestServer(t)
	response := dispatchJSON(t, server, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}})

	if response["jsonrpc"] != "2.0" {
		t.Fatalf("unexpected jsonrpc version: %+v", response)
	}
	result, ok := response["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result: %+v", response)
	}
	serverInfo, ok := result["serverInfo"].(map[string]any)
	if !ok || serverInfo["name"] != "workergraph-mcp" {
		t.Fatalf("unexpected initialize response: %+v", result)
	}
}

func TestDispatchToolsListResponse(t *testing.T) {
	server := newTestServer(t)
	response := dispatchJSON(t, server, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})

	result := response["result"].(map[string]any)
	tools, ok := result["tools"].([]map[string]any)
	if !ok {
		t.Fatalf("unexpected tools payload: %+v", result["tools"])
	}
	if !containsTool(tools, "list_queues") {
		t.Fatalf("expected list_queues tool, got %+v", tools)
	}
}

func TestDispatchToolsCallListQueues(t *testing.T) {
	server := newTestServer(t)
	response := dispatchJSON(t, server, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "list_queues",
			"arguments": map[string]any{
				"environment": "prod",
			},
		},
	})

	result := response["result"].(map[string]any)
	structured := result["structuredContent"].(map[string]any)
	queues, ok := structured["data"].([]domain.Queue)
	if !ok {
		t.Fatalf("unexpected queue payload: %#v", structured["data"])
	}
	if len(queues) != 1 || queues[0].ID != "queue-1" {
		t.Fatalf("unexpected queues: %+v", queues)
	}
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store := memory.NewStore()
	ctx := context.Background()
	for _, queue := range []domain.Queue{
		{ID: "queue-1", WorkspaceID: "ws-1", Name: "payments", Technology: domain.TechnologySidekiq, Environment: "prod", Status: domain.QueueStatusDegraded},
		{ID: "queue-2", WorkspaceID: "ws-1", Name: "emails", Technology: domain.TechnologyCelery, Environment: "staging", Status: domain.QueueStatusHealthy},
	} {
		if err := store.UpsertQueue(ctx, queue); err != nil {
			t.Fatalf("seed queue %s: %v", queue.ID, err)
		}
	}
	return NewServer(store.Queues(), store.Jobs(), store.Attempts(), store.Workers(), store.Incidents(), store.Policies(), store.Owners())
}

func dispatchJSON(t *testing.T, server *Server, payload map[string]any) map[string]any {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	response, err := server.dispatch(context.Background(), string(body))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	return response
}

func containsTool(tools []map[string]any, name string) bool {
	for _, tool := range tools {
		if tool["name"] == name {
			return true
		}
	}
	return false
}
