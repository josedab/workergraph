// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/finops"
)

// GetCostQueues handles GET /v1/cost/queues.
func (h *Handler) GetCostQueues(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	ctx, cancel := storeCtx(r)
	defer cancel()
	if err := h.costEngine.ComputeAll(ctx); err != nil {
		slog.Error("failed to compute cost data", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to compute cost data")
		return
	}
	costs := h.costEngine.ListQueueCosts()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		costs = h.filterQueueCostsByWorkspace(ctx, costs, wsID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": costs})
}

// GetCostOwners handles GET /v1/cost/owners.
func (h *Handler) GetCostOwners(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	costs := h.costEngine.ListOwnerCosts()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		costs = h.filterOwnerCostsByWorkspace(ctx, costs, wsID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": costs})
}

// GetCostAnomalies handles GET /v1/cost/anomalies.
func (h *Handler) GetCostAnomalies(w http.ResponseWriter, r *http.Request) {
	if h.costEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	anomalies := h.costEngine.ListAnomalies()
	if wsID := callerWorkspaceID(r.Context()); wsID != "" {
		ctx, cancel := storeCtx(r)
		defer cancel()
		anomalies = h.filterCostAnomaliesByWorkspace(ctx, anomalies, wsID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": anomalies})
}

// wsQueueIDs returns the set of queue IDs belonging to the given workspace.
func (h *Handler) wsQueueIDs(ctx context.Context, wsID string) map[string]struct{} {
	ids := make(map[string]struct{})
	if h.queues == nil {
		return ids
	}
	queues, err := h.queues.ListQueues(ctx, domain.QueueFilters{WorkspaceID: wsID})
	if err != nil {
		return ids
	}
	for _, q := range queues {
		ids[q.ID] = struct{}{}
	}
	return ids
}

func (h *Handler) filterQueueCostsByWorkspace(ctx context.Context, costs []finops.QueueCost, wsID string) []finops.QueueCost {
	queueIDs := h.wsQueueIDs(ctx, wsID)
	filtered := make([]finops.QueueCost, 0, len(costs))
	for _, c := range costs {
		if _, ok := queueIDs[c.QueueID]; ok {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func (h *Handler) filterOwnerCostsByWorkspace(ctx context.Context, costs []finops.OwnerCost, wsID string) []finops.OwnerCost {
	ownerIDs := make(map[string]struct{})
	queues, err := h.queues.ListQueues(ctx, domain.QueueFilters{WorkspaceID: wsID})
	if err == nil {
		for _, q := range queues {
			if q.OwnerID != "" {
				ownerIDs[q.OwnerID] = struct{}{}
			}
		}
	}
	filtered := make([]finops.OwnerCost, 0, len(costs))
	for _, c := range costs {
		if _, ok := ownerIDs[c.OwnerID]; ok {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func (h *Handler) filterCostAnomaliesByWorkspace(ctx context.Context, anomalies []finops.CostAnomaly, wsID string) []finops.CostAnomaly {
	queueIDs := h.wsQueueIDs(ctx, wsID)
	filtered := make([]finops.CostAnomaly, 0, len(anomalies))
	for _, a := range anomalies {
		if _, ok := queueIDs[a.QueueID]; ok {
			filtered = append(filtered, a)
		}
	}
	return filtered
}
