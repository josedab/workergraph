// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/chaos"
)

// ChaosHandler serves chaos engineering and game day API endpoints.
type ChaosHandler struct {
	engine  *chaos.InjectionEngine
	gameday *chaos.GameDayManager
}

// NewChaosHandler creates a chaos engineering handler.
func NewChaosHandler() *ChaosHandler {
	engine := chaos.NewInjectionEngine()
	return &ChaosHandler{
		engine:  engine,
		gameday: chaos.NewGameDayManager(engine),
	}
}

// InjectFault handles POST /v1/chaos/faults.
func (ch *ChaosHandler) InjectFault(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Type       string            `json:"type"`
		Target     string            `json:"target"`
		DurationMs int64             `json:"duration_ms"`
		Intensity  float64           `json:"intensity"`
		Parameters map[string]string `json:"parameters,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Type == "" || req.Target == "" {
		writeError(w, http.StatusBadRequest, "type and target are required")
		return
	}

	spec := chaos.FaultSpec{
		Type:       chaos.FaultType(req.Type),
		Target:     req.Target,
		Duration:   time.Duration(req.DurationMs) * time.Millisecond,
		Intensity:  req.Intensity,
		Parameters: req.Parameters,
	}

	exec, err := ch.engine.Inject(r.Context(), spec)
	if err != nil {
		slog.Error("chaos: inject fault failed", "error", err)
		writeError(w, http.StatusBadRequest, "failed to inject fault")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": exec})
}

// ListFaults handles GET /v1/chaos/faults.
func (ch *ChaosHandler) ListFaults(w http.ResponseWriter, _ *http.Request) {
	execs := ch.engine.ListExecutions()
	writeJSON(w, http.StatusOK, map[string]any{
		"data":         execs,
		"active_count": ch.engine.ActiveCount(),
	})
}

// AbortFault handles DELETE /v1/chaos/faults/{id}.
func (ch *ChaosHandler) AbortFault(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := ch.engine.Abort(id); err != nil {
		slog.Error("chaos: abort fault failed", "id", id, "error", err)
		writeError(w, http.StatusNotFound, "fault not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"aborted": true})
}

// CreateGameDay handles POST /v1/gameday.
func (ch *ChaosHandler) CreateGameDay(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var gd chaos.GameDay
	if err := json.NewDecoder(r.Body).Decode(&gd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if gd.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	// Use standard scenarios if none provided
	if len(gd.Scenarios) == 0 {
		gd.Scenarios = chaos.StandardScenarios()
	}
	if err := ch.gameday.Create(gd); err != nil {
		slog.Error("chaos: create game day failed", "error", err)
		writeError(w, http.StatusBadRequest, "failed to create game day")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": gd})
}

// StartGameDay handles POST /v1/gameday/{id}/start.
func (ch *ChaosHandler) StartGameDay(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := ch.gameday.Start(r.Context(), id); err != nil {
		slog.Error("chaos: start game day failed", "id", id, "error", err)
		writeError(w, http.StatusNotFound, "game day not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true})
}

// GetGameDay handles GET /v1/gameday/{id}.
func (ch *ChaosHandler) GetGameDay(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	gd, ok := ch.gameday.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "game day not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": gd})
}

// ListGameDays handles GET /v1/gameday.
func (ch *ChaosHandler) ListGameDays(w http.ResponseWriter, _ *http.Request) {
	gds := ch.gameday.List()
	writeJSON(w, http.StatusOK, map[string]any{"data": gds})
}

// AbortGameDay handles POST /v1/gameday/{id}/abort.
func (ch *ChaosHandler) AbortGameDay(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := ch.gameday.Abort(id); err != nil {
		slog.Error("chaos: abort game day failed", "id", id, "error", err)
		writeError(w, http.StatusNotFound, "game day not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"aborted": true})
}
