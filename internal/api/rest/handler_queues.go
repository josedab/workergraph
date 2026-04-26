package rest

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/forecast"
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

// ListWorkers handles GET /v1/workers. It returns workers and their associated
// pools, filtered by pool_id, status, region, and technology.
func (h *Handler) ListWorkers(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePagination(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid request parameters")
		return
	}
	workerStatus := domain.WorkerStatus(r.URL.Query().Get("status"))
	if !workerStatus.Valid() {
		writeError(w, http.StatusBadRequest, "invalid status value")
		return
	}
	workerTech := domain.Technology(r.URL.Query().Get("technology"))
	if !workerTech.Valid() {
		writeError(w, http.StatusBadRequest, "invalid technology value")
		return
	}
	filters := domain.WorkerFilters{WorkspaceID: callerWorkspaceID(r.Context()), PoolID: r.URL.Query().Get("pool_id"), Status: workerStatus, Region: r.URL.Query().Get("region"), Technology: workerTech, Limit: limit, Offset: offset}
	ctx, cancel := storeCtx(r)
	defer cancel()
	workers, err := h.workers.ListWorkers(ctx, filters)
	if err != nil {
		h.writeStoreError(w, err, "failed to list workers")
		return
	}
	pools := []domain.WorkerPool{}
	if h.pools != nil {
		if items, err := h.pools.ListWorkerPools(ctx); err == nil {
			for _, pool := range items {
				if filters.PoolID != "" && pool.ID != filters.PoolID {
					continue
				}
				pools = append(pools, pool)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"workers": workers, "pools": pools}})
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

	depths := make([]float64, len(dataPoints))
	timestamps := make([]time.Time, len(dataPoints))
	for i, dp := range dataPoints {
		depths[i] = dp.BacklogDepthAvg
		timestamps[i] = dp.Timestamp
	}

	// Gather current state
	ctx, cancel := storeCtx(r)
	defer cancel()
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

	state := forecast.CapacityState{
		QueueDepth:     depths[len(depths)-1],
		WorkerCount:    workerCount,
		AvgOccupancy:   avgOccupancy,
		ProcessingRate: 10.0 * float64(workerCount),
	}

	// Parse SLO thresholds from query params
	sloThresholds := map[string]float64{}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("max_backlog"), 64); err == nil && v > 0 {
		sloThresholds["max_backlog_depth"] = v
	}
	if v, err := strconv.ParseFloat(r.URL.Query().Get("max_latency_ms"), 64); err == nil && v > 0 {
		sloThresholds["max_processing_latency_ms"] = v
	}

	plan, err := forecast.GenerateCapacityPlan(queueID, depths, timestamps, state, sloThresholds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "capacity planning failed")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": plan})
}
