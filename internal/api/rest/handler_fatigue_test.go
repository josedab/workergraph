// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/api/rest"
	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func setupFatigueRouter() http.Handler {
	s := memory.NewStore()
	eventBus := bus.New(100)
	handler := rest.NewHandler(
		s, s, s, s, s, s, s, s, s, s, s, s,
		adapter.NewRegistry(), eventBus, nil, s.SLOs(), nil,
	)

	r := chi.NewRouter()
	r.Get("/v1/alerts/fatigue/report", handler.GetAlertFatigueReport)
	return r
}

func TestGetAlertFatigueReport_ReturnsMetrics(t *testing.T) {
	t.Parallel()
	router := setupFatigueRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/alerts/fatigue/report", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]interface{})
	require.True(t, ok)

	assert.NotNil(t, data["generated_at"])
	assert.NotNil(t, data["alerts_per_hour"])
	assert.NotNil(t, data["snooze_rate"])
}

func TestGetAlertFatigueReport_NilFingerprintLibSafe(t *testing.T) {
	t.Parallel()
	router := setupFatigueRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/alerts/fatigue/report", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// Should not panic with nil fingerprint library
	assert.Equal(t, http.StatusOK, rr.Code)
}
