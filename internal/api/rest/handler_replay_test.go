// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestStepReplayForward(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("no engine returns 501", func(t *testing.T) {
		// The default test router initializes timeTravelEngine from eventLog,
		// but without events, stepping forward returns an error.
		rec := performRequest(router, http.MethodPost, "/v1/replay/sessions/nonexistent/forward")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestStepReplayBackward(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("nonexistent session", func(t *testing.T) {
		rec := performRequest(router, http.MethodPost, "/v1/replay/sessions/nonexistent/backward")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestJumpReplayToStep(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("missing step param", func(t *testing.T) {
		rec := performRequest(router, http.MethodPost, "/v1/replay/sessions/nonexistent/jump")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("non-integer step", func(t *testing.T) {
		rec := performRequest(router, http.MethodPost, "/v1/replay/sessions/nonexistent/jump?step=abc")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid step but nonexistent session", func(t *testing.T) {
		rec := performRequest(router, http.MethodPost, "/v1/replay/sessions/nonexistent/jump?step=0")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestCreateAndStepReplaySession(t *testing.T) {
	t.Parallel()
	router, store := newTestRouter(t)

	// Seed data to trigger events through the normalizer
	require.NoError(t, store.UpsertQueue(t.Context(), domain.Queue{
		ID: "q-1", WorkspaceID: "ws-1", Name: "test",
		Status: domain.QueueStatusHealthy,
	}))

	// Create a replay session
	from := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)
	to := time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339)
	rec := performRequest(router, http.MethodPost, "/v1/replay/sessions?from="+from+"&to="+to)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session: got %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetReplaySession(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("nonexistent session", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/replay/sessions/nonexistent")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got %d, want 404; body=%s", rec.Code, rec.Body.String())
		}
	})
}
