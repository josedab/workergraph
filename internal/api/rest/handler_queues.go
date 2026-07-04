// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/forecast"
	"github.com/workergraph/workergraph/internal/metrics"
)

// ListQueues handles GET /v1/queues. It returns queues filtered by environment,
// risk level, status, owner, and technology with pagination support.
func (h *Handler) ListQueues(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	riskLevel := domain.RiskLevel(r.URL.Query().Get("risk_level"))
	if !riskLevel.Valid() {
		writeError(w, http.StatusBadRequest, "invalid risk_level value")
		return
	}
	status := domain.QueueStatus(r.URL.Query().Get("status"))
	if !status.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	technology := domain.Technology(r.URL.Query().Get("technology"))
	if !technology.Valid() {
		writeError(w, http.StatusBadRequest, "invalid technology value")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	queues, err := h.queues.ListQueues(ctx, domain.QueueFilters{WorkspaceID: callerWorkspaceID(r.Context()), Environment: r.URL.Query().Get("environment"), RiskLevel: riskLevel, Status: status, OwnerID: r.URL.Query().Get("owner_id"), Technology: technology, Limit: limit, Offset: offset})
	if err != nil {
		h.writeStoreError(w, err, "failed to list queues")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": queues})
}

// GetQueue handles GET /v1/queues/{queue_id}. It returns queue details along
// with the associated owner and policies when available.
func (h *Handler) GetQueue(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	queue, err := h.queues.GetQueue(ctx, queueID)
	if err != nil {
		h.writeStoreError(w, err, "queue not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && queue.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "queue not found")
		return
	}
	response := map[string]any{"data": queue}
	if h.owners != nil && queue.OwnerID != "" {
		if owner, ok, err := h.findOwner(ctx, queue.OwnerID); err == nil && ok {
			response["owner"] = owner
		}
	}
	if h.policies != nil && len(queue.PolicyIDs) > 0 {
		if policies, err := h.policies.ListPolicies(ctx); err == nil {
			selected := make([]domain.Policy, 0, len(queue.PolicyIDs))
			for _, policy := range policies {
				for _, id := range queue.PolicyIDs {
					if policy.ID == id {
						selected = append(selected, policy)
						break
					}
				}
			}
			response["policies"] = selected
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// GetJob handles GET /v1/jobs/{job_id}. It returns the job, its attempts,
// the parent queue, and the queue owner.
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "job_id")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "job_id is required")
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	job, err := h.jobs.GetJob(ctx, jobID)
	if err != nil {
		h.writeStoreError(w, err, "job not found")
		return
	}
	if wsID := callerWorkspaceID(r.Context()); wsID != "" && job.WorkspaceID != wsID {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	attempts, err := h.findAttemptsByJob(ctx, job.ID)
	if err != nil {
		h.writeStoreError(w, err, "failed to load job attempts")
		return
	}
	response := map[string]any{"job": job, "attempts": attempts}
	if queue, err := h.queues.GetQueue(ctx, job.QueueID); err == nil {
		response["queue"] = queue
		if owner, ok, err := h.findOwner(ctx, queue.OwnerID); err == nil && ok {
			response["owner"] = owner
		}
	}
	writeJSON(w, http.StatusOK, response)
}

// QueueForecast handles GET /v1/queues/{queue_id}/forecast. It returns queue
// depth predictions using Holt-Winters exponential smoothing.
func (h *Handler) QueueForecast(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}

	// Validate queue ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		q, err := h.queues.GetQueue(ctx, queueID)
		if err != nil || (q.WorkspaceID != "" && q.WorkspaceID != wsID) {
			writeError(w, http.StatusNotFound, "queue not found")
			return
		}
	}

	horizon := 4 * time.Hour
	if hs := r.URL.Query().Get("horizon"); hs != "" {
		if d, err := time.ParseDuration(hs); err == nil && d > 0 {
			horizon = d
		}
	}
	threshold := 0.0
	if ts := r.URL.Query().Get("threshold"); ts != "" {
		if v, err := strconv.ParseFloat(ts, 64); err == nil && v > 0 {
			threshold = v
		}
	}

	if h.metrics == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics store not available")
		return
	}

	end := time.Now().UTC()
	start := end.Add(-24 * time.Hour)
	dataPoints := h.metrics.Query(queueID, start, end, 5*time.Minute)

	if len(dataPoints) < 3 {
		writeError(w, http.StatusUnprocessableEntity, "insufficient historical data for forecasting")
		return
	}

	depths := make([]float64, len(dataPoints))
	timestamps := make([]time.Time, len(dataPoints))
	for i, dp := range dataPoints {
		depths[i] = dp.BacklogDepthAvg
		timestamps[i] = dp.Timestamp
	}

	result, err := forecast.ForecastQueue(queueID, depths, timestamps, horizon, threshold)
	if err != nil {
		slog.Error("forecast failed", "error", err, "queue_id", queueID)
		writeError(w, http.StatusInternalServerError, "forecast failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": result})
}

// QueueMetrics handles GET /v1/queues/{queue_id}/metrics. It returns
// historical time-series data for the queue with configurable range and resolution.
func (h *Handler) QueueMetrics(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}

	// Validate queue ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		q, err := h.queues.GetQueue(ctx, queueID)
		if err != nil || (q.WorkspaceID != "" && q.WorkspaceID != wsID) {
			writeError(w, http.StatusNotFound, "queue not found")
			return
		}
	}

	if h.metrics == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}

	rangeStr := r.URL.Query().Get("range")
	resolutionStr := r.URL.Query().Get("resolution")

	duration := 24 * time.Hour
	if rangeStr != "" {
		if d, err := time.ParseDuration(rangeStr); err == nil && d > 0 {
			duration = d
		}
	}

	resolution := 5 * time.Minute
	if resolutionStr != "" {
		if d, err := time.ParseDuration(resolutionStr); err == nil && d > 0 {
			resolution = d
		}
	}

	end := time.Now().UTC()
	start := end.Add(-duration)

	data := h.metrics.Query(queueID, start, end, resolution)
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

// QueueCapacityPlan handles GET /v1/queues/{queue_id}/capacity-plan.
// It generates a comprehensive capacity plan with SLO violation predictions.
func (h *Handler) QueueCapacityPlan(w http.ResponseWriter, r *http.Request) {
	queueID := chi.URLParam(r, "queue_id")
	if queueID == "" {
		writeError(w, http.StatusBadRequest, "queue_id is required")
		return
	}

	// Validate queue ownership
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		q, err := h.queues.GetQueue(ctx, queueID)
		if err != nil || (q.WorkspaceID != "" && q.WorkspaceID != wsID) {
			writeError(w, http.StatusNotFound, "queue not found")
			return
		}
	}

	if h.metrics == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics store not available")
		return
	}

	end := time.Now().UTC()
	start := end.Add(-24 * time.Hour)
	dataPoints := h.metrics.Query(queueID, start, end, 5*time.Minute)

	if len(dataPoints) < 3 {
		writeError(w, http.StatusUnprocessableEntity, "insufficient historical data for capacity planning")
		return
	}

	depths, timestamps := capacityHistoryFromDataPoints(dataPoints)

	ctx, cancel := storeCtx(r)
	defer cancel()
	state := h.currentCapacityState(ctx, depths[len(depths)-1])
	sloThresholds := capacitySLOThresholdsFromQuery(r)

	plan, err := forecast.GenerateCapacityPlan(queueID, depths, timestamps, state, sloThresholds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "capacity planning failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": plan})
}

// capacityHistoryFromDataPoints splits a series of metric rollups into
// parallel backlog-depth and timestamp slices, in the order returned by
// MetricsStore.Query.
func capacityHistoryFromDataPoints(dataPoints []metrics.RollupPoint) ([]float64, []time.Time) {
	depths := make([]float64, len(dataPoints))
	timestamps := make([]time.Time, len(dataPoints))
	for i, dp := range dataPoints {
		depths[i] = dp.BacklogDepthAvg
		timestamps[i] = dp.Timestamp
	}
	return depths, timestamps
}

// currentCapacityState gathers the current worker count and average
// occupancy to build the forecast.CapacityState used for capacity planning.
func (h *Handler) currentCapacityState(ctx context.Context, currentDepth float64) forecast.CapacityState {
	workerCount := 0
	avgOccupancy := 0.0
	if workers, err := h.workers.ListWorkers(ctx, domain.WorkerFilters{Limit: 100}); err == nil {
		workerCount = len(workers)
		for _, w := range workers {
			avgOccupancy += w.Occupancy
		}
		if workerCount > 0 {
			avgOccupancy /= float64(workerCount)
		}
	}
	return forecast.CapacityState{
		QueueDepth:     currentDepth,
		WorkerCount:    workerCount,
		AvgOccupancy:   avgOccupancy,
		ProcessingRate: 10.0 * float64(workerCount),
	}
}

// capacitySLOThresholdsFromQuery parses the optional max_backlog and
// max_latency_ms query parameters into the SLO threshold map expected by
// forecast.GenerateCapacityPlan, silently ignoring unparseable or
// non-positive values (same as the inline behavior it replaces).
func capacitySLOThresholdsFromQuery(r *http.Request) map[string]float64 {
	sloThresholds := map[string]float64{}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("max_backlog"), 64); err == nil && v > 0 {
		sloThresholds["max_backlog_depth"] = v
	}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("max_latency_ms"), 64); err == nil && v > 0 {
		sloThresholds["max_processing_latency_ms"] = v
	}
	return sloThresholds
}
