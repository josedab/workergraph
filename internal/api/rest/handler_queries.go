// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// GetSnapshot handles GET /v1/snapshot?at=<timestamp>.
func (h *Handler) GetSnapshot(w http.ResponseWriter, r *http.Request) {
	if h.replayEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "event replay not available")
		return
	}

	atStr := r.URL.Query().Get("at")
	if atStr == "" {
		writeError(w, http.StatusBadRequest, "at parameter is required (RFC3339 timestamp)")
		return
	}
	at, err := time.Parse(time.RFC3339, atStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid timestamp format, use RFC3339")
		return
	}

	snapshot, err := h.replayEngine.SnapshotAt(r.Context(), at)
	if err != nil {
		slog.Error("replay failed", "error", err, "at", atStr)
		writeError(w, http.StatusInternalServerError, "replay failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": snapshot})
}

// GetSnapshotDiff handles GET /v1/snapshot/diff?from=<t1>&to=<t2>.
func (h *Handler) GetSnapshotDiff(w http.ResponseWriter, r *http.Request) {
	if h.replayEngine == nil {
		writeError(w, http.StatusServiceUnavailable, "event replay not available")
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	if fromStr == "" || toStr == "" {
		writeError(w, http.StatusBadRequest, "from and to parameters are required (RFC3339)")
		return
	}

	from, err := time.Parse(time.RFC3339, fromStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid from timestamp")
		return
	}
	to, err := time.Parse(time.RFC3339, toStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid to timestamp")
		return
	}

	diff, err := h.replayEngine.DiffBetween(r.Context(), from, to)
	if err != nil {
		slog.Error("diff failed", "error", err, "from", fromStr, "to", toStr)
		writeError(w, http.StatusInternalServerError, "diff failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": diff})
}

// QueryNLQ handles POST /v1/query for natural language queries.
func (h *Handler) QueryNLQ(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if h.queryParser == nil {
		writeError(w, http.StatusServiceUnavailable, "query parser not available")
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Query == "" {
		writeError(w, http.StatusBadRequest, "query is required")
		return
	}
	result, err := h.queryParser.Parse(r.Context(), req.Query)
	if err != nil {
		slog.Error("query failed", "error", err, "query", req.Query)
		writeError(w, http.StatusInternalServerError, "query processing failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// QuerySuggestions handles GET /v1/query/suggestions.
func (h *Handler) QuerySuggestions(w http.ResponseWriter, r *http.Request) {
	if h.queryParser == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []string{}})
		return
	}
	prefix := r.URL.Query().Get("q")
	suggestions := h.queryParser.Suggestions(prefix)
	writeJSON(w, http.StatusOK, map[string]any{"data": suggestions})
}

// GraphQuery handles POST /v1/graph/query. It executes a graph query against
// the operational graph and returns matching nodes and edges.
func (h *Handler) GraphQuery(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	var query domain.GraphQuery
	if err := json.Unmarshal(payload, &query); err != nil || query.Entity == "" {
		var wrapped struct {
			Query domain.GraphQuery `json:"query"`
		}
		if wrapErr := json.Unmarshal(payload, &wrapped); wrapErr != nil || wrapped.Query.Entity == "" {
			writeError(w, http.StatusBadRequest, "invalid graph query payload")
			return
		}
		query = wrapped.Query
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	resp, err := h.graph.QueryGraph(ctx, query)
	if err != nil {
		h.writeStoreError(w, err, "failed to execute graph query")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": resp})
}
