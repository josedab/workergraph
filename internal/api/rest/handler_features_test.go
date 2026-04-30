// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestListTraces(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	// Seed jobs with correlation IDs across two queues
	store.Queues().UpsertQueue(context.Background(), domain.Queue{ID: "q-1", Name: "orders"})
	store.Queues().UpsertQueue(context.Background(), domain.Queue{ID: "q-2", Name: "emails"})
	store.Jobs().UpsertJob(context.Background(), domain.Job{ID: "j-1", QueueID: "q-1", CorrelationID: "corr-abc", Status: domain.JobStatusSucceeded, CreatedAt: time.Now()})
	store.Jobs().UpsertJob(context.Background(), domain.Job{ID: "j-2", QueueID: "q-2", CorrelationID: "corr-abc", Status: domain.JobStatusSucceeded, CreatedAt: time.Now()})

	rec := performRequest(router, http.MethodGet, "/v1/traces?limit=10")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	data, _ := resp["data"].([]any)
	if len(data) == 0 {
		t.Fatal("expected at least one cross-queue trace")
	}
}

func TestGetTrace(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	store.Queues().UpsertQueue(context.Background(), domain.Queue{ID: "q-1", Name: "processing"})
	store.Jobs().UpsertJob(context.Background(), domain.Job{ID: "j-1", QueueID: "q-1", CorrelationID: "corr-xyz", Status: domain.JobStatusSucceeded, CreatedAt: time.Now(), UpdatedAt: time.Now()})

	t.Run("valid correlation ID", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/traces/corr-xyz")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["data"] == nil {
			t.Fatal("expected trace data")
		}
	})

	t.Run("missing correlation ID", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/traces/nonexistent")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestAlertStates(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performRequest(router, http.MethodGet, "/v1/alerts/states")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAcknowledgeAlert_NotFound(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performRequest(router, http.MethodPost, "/v1/alerts/nonexistent/acknowledge")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestSnoozeAlert(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performJSONRequest(router, http.MethodPost, "/v1/alerts/test-fp/snooze",
		map[string]string{"duration": "15m"})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestListFingerprints(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performRequest(router, http.MethodGet, "/v1/fingerprints")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetPlaybookSuggestions_MissingParam(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performJSONRequest(router, http.MethodPost, "/v1/fingerprints/match", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestWarRoomCRUD(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// Create room
	rec := performJSONRequest(router, http.MethodPost, "/v1/rooms",
		map[string]string{"incident_id": "inc-1", "title": "Test Room", "created_by": "admin"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var createResp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &createResp)
	room := createResp["data"].(map[string]any)
	roomID := room["id"].(string)

	// Get room
	rec = performRequest(router, http.MethodGet, "/v1/rooms/"+roomID)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d", rec.Code)
	}

	// List rooms
	rec = performRequest(router, http.MethodGet, "/v1/rooms")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", rec.Code)
	}

	// Add annotation
	rec = performJSONRequest(router, http.MethodPost, "/v1/rooms/"+roomID+"/annotations",
		map[string]string{"user_id": "user-1", "text": "root cause found", "category": "investigation"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("annotate: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Resolve room
	rec = performRequest(router, http.MethodPost, "/v1/rooms/"+roomID+"/resolve")
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve: expected 200, got %d", rec.Code)
	}

	// Get report
	rec = performRequest(router, http.MethodGet, "/v1/rooms/"+roomID+"/report")
	if rec.Code != http.StatusOK {
		t.Fatalf("report: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestWarRoom_CreateMissingIncident(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	rec := performJSONRequest(router, http.MethodPost, "/v1/rooms",
		map[string]string{"title": "No incident"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestFederationMesh(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	// List peers (initially just self)
	rec := performRequest(router, http.MethodGet, "/v1/federation/mesh/peers")
	if rec.Code != http.StatusOK {
		t.Fatalf("list peers: expected 200, got %d", rec.Code)
	}

	// Add peer
	rec = performJSONRequest(router, http.MethodPost, "/v1/federation/mesh/peers",
		map[string]string{"node_id": "node-2", "endpoint": "https://node2.example.com", "region": "eu-west-1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add peer: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Get leader
	rec = performRequest(router, http.MethodGet, "/v1/federation/mesh/leader")
	if rec.Code != http.StatusOK {
		t.Fatalf("leader: expected 200, got %d", rec.Code)
	}

	// Cross-region incidents
	rec = performRequest(router, http.MethodGet, "/v1/federation/mesh/incidents")
	if rec.Code != http.StatusOK {
		t.Fatalf("mesh incidents: expected 200, got %d", rec.Code)
	}

	// Remove peer
	rec = performRequest(router, http.MethodDelete, "/v1/federation/mesh/peers/node-2")
	if rec.Code != http.StatusOK {
		t.Fatalf("remove peer: expected 200, got %d", rec.Code)
	}
}

func TestComplianceReport(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	store.Audit().AppendAuditEntry(context.Background(), domain.AuditEntry{
		ID: "ae-1", Action: "policy.created", Actor: "admin",
		TargetType: "policy", TargetID: "p-1", CreatedAt: time.Now(),
	})

	t.Run("JSON format", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/compliance/reports?framework=soc2", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("CSV format", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/compliance/reports?framework=soc2&format=csv", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/csv" {
			t.Fatalf("expected text/csv, got %s", ct)
		}
	})

	t.Run("list frameworks", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/compliance/frameworks")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}

func TestReplaySession(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("create session", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/replay/sessions", nil)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("get nonexistent session", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/replay/sessions/nonexistent")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}
