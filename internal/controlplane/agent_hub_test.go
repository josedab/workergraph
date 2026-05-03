// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func setupAgentHub(t *testing.T) (*AgentHub, *ControlPlane, string) {
	t.Helper()
	cp := New(nil)
	result, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "test-ws",
		OwnerEmail:    "test@example.com",
		PlanID:        "free",
	})
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}

	var received []domain.Envelope
	var mu sync.Mutex
	hub := NewAgentHub(cp, func(env domain.Envelope) {
		mu.Lock()
		received = append(received, env)
		mu.Unlock()
	})
	return hub, cp, result.AgentToken.Token
}

func TestHandlePush_ValidToken(t *testing.T) {
	hub, _, token := setupAgentHub(t)

	req := AgentPushRequest{
		AgentToken: token,
		Version:    "1.0.0",
		Envelopes: []domain.Envelope{
			{EventID: "e1", EntityType: "queue"},
			{EventID: "e2", EntityType: "queue"},
		},
	}
	resp, err := hub.HandlePush(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Accepted != 2 {
		t.Errorf("expected 2 accepted, got %d", resp.Accepted)
	}
	if resp.Rejected != 0 {
		t.Errorf("expected 0 rejected, got %d", resp.Rejected)
	}
	if resp.Message != "ok" {
		t.Errorf("expected 'ok', got %s", resp.Message)
	}
}

func TestHandlePush_InvalidToken(t *testing.T) {
	hub, _, _ := setupAgentHub(t)

	req := AgentPushRequest{AgentToken: "invalid-token", Envelopes: []domain.Envelope{{EventID: "e1"}}}
	_, err := hub.HandlePush(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
}

func TestHandlePush_WorkspaceIsolation(t *testing.T) {
	cp := New(nil)
	result, err := cp.ProvisionWorkspace(ProvisionRequest{
		WorkspaceName: "ws-1",
		OwnerEmail:    "owner@test.com",
		PlanID:        "free",
	})
	if err != nil {
		t.Fatalf("provision failed: %v", err)
	}

	var received []domain.Envelope
	var mu sync.Mutex
	hub := NewAgentHub(cp, func(env domain.Envelope) {
		mu.Lock()
		received = append(received, env)
		mu.Unlock()
	})

	// Push with a different workspace ID - should be overwritten by token's workspace
	req := AgentPushRequest{
		AgentToken: result.AgentToken.Token,
		Version:    "1.0.0",
		Envelopes:  []domain.Envelope{{EventID: "e1", WorkspaceID: "attacker-ws"}},
	}
	hub.HandlePush(context.Background(), req)

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 envelope, got %d", len(received))
	}
	if received[0].WorkspaceID != result.WorkspaceID {
		t.Errorf("workspace should be stamped from token: got %s, want %s", received[0].WorkspaceID, result.WorkspaceID)
	}
}

func TestHandlePush_UpdatesConnection(t *testing.T) {
	hub, _, token := setupAgentHub(t)

	req := AgentPushRequest{AgentToken: token, Version: "1.0.0", Envelopes: []domain.Envelope{{EventID: "e1"}}}
	hub.HandlePush(context.Background(), req)

	conns := hub.ListConnections()
	if len(conns) != 1 {
		t.Fatalf("expected 1 connection, got %d", len(conns))
	}
	if conns[0].Status != "connected" {
		t.Errorf("expected connected, got %s", conns[0].Status)
	}
	if conns[0].PushCount != 1 {
		t.Errorf("expected push count 1, got %d", conns[0].PushCount)
	}

	// Second push updates count
	hub.HandlePush(context.Background(), req)
	conns = hub.ListConnections()
	if conns[0].PushCount != 2 {
		t.Errorf("expected push count 2, got %d", conns[0].PushCount)
	}
}

func TestListConnections_Empty(t *testing.T) {
	hub, _, _ := setupAgentHub(t)
	conns := hub.ListConnections()
	if len(conns) != 0 {
		t.Fatalf("expected 0 connections, got %d", len(conns))
	}
}

func TestDisconnectStale(t *testing.T) {
	hub, _, token := setupAgentHub(t)

	req := AgentPushRequest{AgentToken: token, Version: "1.0.0", Envelopes: []domain.Envelope{{EventID: "e1"}}}
	hub.HandlePush(context.Background(), req)

	if len(hub.ListConnections()) != 1 {
		t.Fatal("expected 1 connection")
	}

	// Disconnect agents that haven't pushed in 1ms
	require.Eventually(t, func() bool {
		return hub.DisconnectStale(1*time.Millisecond) == 1
	}, 5*time.Second, time.Millisecond)
	if len(hub.ListConnections()) != 0 {
		t.Fatal("expected 0 connections after stale disconnect")
	}
}

func TestDisconnectStale_RecentNotDisconnected(t *testing.T) {
	hub, _, token := setupAgentHub(t)

	req := AgentPushRequest{AgentToken: token, Version: "1.0.0", Envelopes: []domain.Envelope{{EventID: "e1"}}}
	hub.HandlePush(context.Background(), req)

	count := hub.DisconnectStale(1 * time.Hour)
	if count != 0 {
		t.Errorf("expected 0 disconnected for recent agent, got %d", count)
	}
}

func TestHTTPHandler_Push(t *testing.T) {
	hub, _, token := setupAgentHub(t)
	handler := hub.HTTPHandler()

	body, _ := json.Marshal(AgentPushRequest{
		AgentToken: token,
		Version:    "1.0.0",
		Envelopes:  []domain.Envelope{{EventID: "e1", EntityType: "queue"}},
	})

	req := httptest.NewRequest("POST", "/v1/agent/push", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHTTPHandler_Push_NoToken(t *testing.T) {
	hub, _, _ := setupAgentHub(t)
	handler := hub.HTTPHandler()

	body, _ := json.Marshal(AgentPushRequest{Envelopes: []domain.Envelope{{EventID: "e1"}}})
	req := httptest.NewRequest("POST", "/v1/agent/push", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestHTTPHandler_Push_InvalidJSON(t *testing.T) {
	hub, _, _ := setupAgentHub(t)
	handler := hub.HTTPHandler()

	req := httptest.NewRequest("POST", "/v1/agent/push", bytes.NewReader([]byte("invalid")))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHTTPHandler_Heartbeat(t *testing.T) {
	hub, _, token := setupAgentHub(t)
	handler := hub.HTTPHandler()

	body, _ := json.Marshal(map[string]interface{}{
		"agent_token": token,
		"metadata":    map[string]string{"hostname": "node-1"},
	})
	req := httptest.NewRequest("POST", "/v1/agent/heartbeat", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	conns := hub.ListConnections()
	if len(conns) != 1 {
		t.Fatalf("expected 1 connection after heartbeat, got %d", len(conns))
	}
}

func TestHTTPHandler_Heartbeat_InvalidToken(t *testing.T) {
	hub, _, _ := setupAgentHub(t)
	handler := hub.HTTPHandler()

	body, _ := json.Marshal(map[string]interface{}{"agent_token": "bad-token"})
	req := httptest.NewRequest("POST", "/v1/agent/heartbeat", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestHTTPHandler_ListConnections(t *testing.T) {
	hub, _, token := setupAgentHub(t)
	handler := hub.HTTPHandler()

	// Push first to create a connection
	pushBody, _ := json.Marshal(AgentPushRequest{AgentToken: token, Version: "1.0.0", Envelopes: []domain.Envelope{{EventID: "e1"}}})
	pushReq := httptest.NewRequest("POST", "/v1/agent/push", bytes.NewReader(pushBody))
	hub.HTTPHandler().ServeHTTP(httptest.NewRecorder(), pushReq)

	req := httptest.NewRequest("GET", "/v1/agent/connections", nil)
	req.Header.Set("X-Agent-Token", token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var result map[string]interface{}
	json.Unmarshal(rec.Body.Bytes(), &result)
	data, ok := result["data"].([]interface{})
	if !ok {
		t.Fatalf("expected data array, got %T", result["data"])
	}
	if len(data) != 1 {
		t.Fatalf("expected 1 connection, got %d", len(data))
	}
}

func TestHandlePush_ConcurrentSafety(t *testing.T) {
	hub, _, token := setupAgentHub(t)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := AgentPushRequest{
				AgentToken: token,
				Version:    "1.0.0",
				Envelopes:  []domain.Envelope{{EventID: "e-" + string(rune('0'+idx))}},
			}
			hub.HandlePush(context.Background(), req)
		}(i)
	}
	wg.Wait()

	conns := hub.ListConnections()
	if len(conns) != 1 {
		t.Fatalf("expected 1 connection, got %d", len(conns))
	}
	if conns[0].PushCount != 50 {
		t.Errorf("expected push count 50, got %d", conns[0].PushCount)
	}
}

func TestOnboard(t *testing.T) {
	cp := New(nil)
	flow := NewOnboardingFlow(cp)

	result, err := flow.Onboard(ProvisionRequest{
		WorkspaceName: "acme",
		OwnerEmail:    "admin@acme.com",
		PlanID:        "free",
	})
	if err != nil {
		t.Fatalf("onboard failed: %v", err)
	}
	if result.InstallCmd == "" {
		t.Error("expected install command")
	}
	if result.DashboardURL == "" {
		t.Error("expected dashboard URL")
	}
	if result.DocsURL == "" {
		t.Error("expected docs URL")
	}
	if result.Provision == nil {
		t.Fatal("expected provision result")
	}
}
