// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/store/replay"
)

// GetReplaySession handles GET /v1/replay/sessions/{session_id}.
func (h *Handler) GetReplaySession(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "session_id")
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "session_id is required")
		return
	}

	if h.timeTravelEngine == nil {
		writeError(w, http.StatusNotImplemented, "time-travel not available")
		return
	}

	session, err := h.timeTravelEngine.GetSession(sessionID)
	if err != nil {
		slog.Error("replay session not found", "session_id", sessionID, "error", err)
		writeError(w, http.StatusNotFound, "replay session not found")
		return
	}

	if wsID := callerWorkspaceID(r.Context()); wsID != "" && session.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "replay session not found")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": session})
}

// CreateReplaySession handles POST /v1/replay/sessions.
func (h *Handler) CreateReplaySession(w http.ResponseWriter, r *http.Request) {
	if h.timeTravelEngine == nil {
		writeError(w, http.StatusNotImplemented, "time-travel not available")
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'from' timestamp: use RFC3339 format")
			return
		}
	} else {
		from = time.Now().Add(-1 * time.Hour)
	}
	if toStr != "" {
		to, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'to' timestamp: use RFC3339 format")
			return
		}
	} else {
		to = time.Now()
	}

	session, err := h.timeTravelEngine.CreateSession(r.Context(), from, to)
	if err != nil {
		slog.Error("failed to create replay session", "error", err)
		writeError(w, http.StatusBadRequest, "failed to create replay session")
		return
	}

	// Associate session with caller's workspace
	session.WorkspaceID = callerWorkspaceID(r.Context())

	writeJSON(w, http.StatusCreated, map[string]any{"data": session})
}

// StepReplayForward handles POST /v1/replay/sessions/{session_id}/forward.
func (h *Handler) StepReplayForward(w http.ResponseWriter, r *http.Request) {
	if h.timeTravelEngine == nil {
		writeError(w, http.StatusNotImplemented, "time-travel not available")
		return
	}
	sessionID := chi.URLParam(r, "session_id")
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		session, err := h.timeTravelEngine.GetSession(sessionID)
		if err != nil || session.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "replay session not found")
			return
		}
	}
	snap, err := h.timeTravelEngine.StepForward(r.Context(), sessionID)
	if err != nil {
		slog.Error("replay step forward failed", "session_id", sessionID, "error", err)
		writeError(w, http.StatusBadRequest, "failed to step forward")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": snap})
}

// StepReplayBackward handles POST /v1/replay/sessions/{session_id}/backward.
func (h *Handler) StepReplayBackward(w http.ResponseWriter, r *http.Request) {
	if h.timeTravelEngine == nil {
		writeError(w, http.StatusNotImplemented, "time-travel not available")
		return
	}
	sessionID := chi.URLParam(r, "session_id")
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		session, err := h.timeTravelEngine.GetSession(sessionID)
		if err != nil || session.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "replay session not found")
			return
		}
	}
	snap, err := h.timeTravelEngine.StepBackward(r.Context(), sessionID)
	if err != nil {
		slog.Error("replay step backward failed", "session_id", sessionID, "error", err)
		writeError(w, http.StatusBadRequest, "failed to step backward")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": snap})
}

// JumpReplayToStep handles POST /v1/replay/sessions/{session_id}/jump.
func (h *Handler) JumpReplayToStep(w http.ResponseWriter, r *http.Request) {
	if h.timeTravelEngine == nil {
		writeError(w, http.StatusNotImplemented, "time-travel not available")
		return
	}
	sessionID := chi.URLParam(r, "session_id")
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		session, err := h.timeTravelEngine.GetSession(sessionID)
		if err != nil || session.WorkspaceID != wsID {
			writeError(w, http.StatusNotFound, "replay session not found")
			return
		}
	}
	stepStr := r.URL.Query().Get("step")
	step, err := strconv.Atoi(stepStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "step must be an integer")
		return
	}
	snap, err := h.timeTravelEngine.JumpToStep(r.Context(), sessionID, step)
	if err != nil {
		slog.Error("replay jump failed", "session_id", sessionID, "step", step, "error", err)
		writeError(w, http.StatusBadRequest, "failed to jump to step")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": snap})
}

// initTimeTravelEngine initializes the time-travel engine lazily.
func (h *Handler) initTimeTravelEngine() *replay.TimeTravelEngine {
	if h.timeTravelEngine != nil {
		return h.timeTravelEngine
	}
	if h.eventLog != nil {
		h.timeTravelEngine = replay.NewTimeTravelEngine(h.eventLog)
	}
	return h.timeTravelEngine
}
