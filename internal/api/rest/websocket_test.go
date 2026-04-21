package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
)

func testEnvelope(entityType, entityID, severity string) domain.Envelope {
	return domain.Envelope{
		EventID:    "evt-test",
		EntityType: entityType,
		EntityID:   entityID,
		EventType:  "test",
		OccurredAt: time.Now(),
		Normalized: domain.NormalizedData{QueueID: entityID},
		SourceMetadata: map[string]interface{}{
			"severity": severity,
		},
	}
}

func TestWebSocketHandler_RejectsNonUpgrade(t *testing.T) {
	eb := bus.New(10)
	handler := NewWebSocketHandler(eb)

	req := httptest.NewRequest(http.MethodGet, "/v1/ws", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-upgrade request, got %d", rr.Code)
	}
}

func TestWebSocketHandler_RequiresSecKey(t *testing.T) {
	eb := bus.New(10)
	handler := NewWebSocketHandler(eb)

	req := httptest.NewRequest(http.MethodGet, "/v1/ws", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing Sec-WebSocket-Key, got %d", rr.Code)
	}
}

func TestWsFilterUpdate_EmptyFields(t *testing.T) {
	// Verify empty filter matches all envelopes (same as SSE behavior)
	eb := bus.New(10)
	_ = NewWebSocketHandler(eb)

	// matchesWSFilter should behave same as matchesFilter
	env := testEnvelope("queue", "q-1", "sev1")
	if !matchesWSFilter(env, "", "", "") {
		t.Error("empty filter should match all envelopes")
	}
	if !matchesWSFilter(env, "queue", "", "") {
		t.Error("matching entity_type should pass")
	}
	if matchesWSFilter(env, "worker", "", "") {
		t.Error("non-matching entity_type should not pass")
	}
}
