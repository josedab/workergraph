// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"

	"github.com/workergraph/workergraph/internal/domain"
)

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
