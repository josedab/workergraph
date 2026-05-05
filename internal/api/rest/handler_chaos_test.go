// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/api/rest"
)

func chaosRouter() http.Handler {
	ch := rest.NewChaosHandler()
	r := chi.NewRouter()
	r.Post("/v1/chaos/faults", ch.InjectFault)
	r.Get("/v1/chaos/faults", ch.ListFaults)
	r.Delete("/v1/chaos/faults/{id}", ch.AbortFault)
	r.Post("/v1/gameday", ch.CreateGameDay)
	r.Post("/v1/gameday/{id}/start", ch.StartGameDay)
	r.Get("/v1/gameday/{id}", ch.GetGameDay)
	r.Get("/v1/gameday", ch.ListGameDays)
	r.Post("/v1/gameday/{id}/abort", ch.AbortGameDay)
	return r
}

// --- InjectFault tests ---

func TestInjectFault_ValidRequest(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	body, _ := json.Marshal(map[string]interface{}{
		"type":        "queue_delay",
		"target":      "q-1",
		"duration_ms": 100,
		"intensity":   0.5,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chaos/faults", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.NotNil(t, resp["data"])
}

func TestInjectFault_InvalidType(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	body, _ := json.Marshal(map[string]interface{}{
		"type":   "invalid_type",
		"target": "q-1",
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chaos/faults", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestInjectFault_MissingFields(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	// Missing type and target
	body, _ := json.Marshal(map[string]interface{}{
		"intensity": 0.5,
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/chaos/faults", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestInjectFault_InvalidJSON(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodPost, "/v1/chaos/faults", bytes.NewReader([]byte("not json")))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// --- AbortFault tests ---

func TestAbortFault_UnknownID(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodDelete, "/v1/chaos/faults/nonexistent", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// --- ListFaults tests ---

func TestListFaults_Empty(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/chaos/faults", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.NotNil(t, resp["data"])
}

// --- CreateGameDay tests ---

func TestCreateGameDay_ValidRequest(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	body, _ := json.Marshal(map[string]interface{}{
		"name": "Test Game Day",
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/gameday", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
}

func TestCreateGameDay_MissingName(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	body, _ := json.Marshal(map[string]interface{}{})

	req := httptest.NewRequest(http.MethodPost, "/v1/gameday", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// --- GetGameDay tests ---

func TestGetGameDay_NotFound(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/gameday/nonexistent", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// --- ListGameDays tests ---

func TestListGameDays_Empty(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/gameday", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

// --- AbortGameDay tests ---

func TestAbortGameDay_NotFound(t *testing.T) {
	t.Parallel()
	router := chaosRouter()

	req := httptest.NewRequest(http.MethodPost, "/v1/gameday/nonexistent/abort", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}
