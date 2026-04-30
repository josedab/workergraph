// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/audit"
)

var (
	complianceGenOnce sync.Once
	complianceGen     *audit.ReportGenerator
)

func (h *Handler) getComplianceGenerator() *audit.ReportGenerator {
	complianceGenOnce.Do(func() {
		complianceGen = audit.NewReportGenerator(h.audit)
	})
	return complianceGen
}

// ListComplianceFrameworks handles GET /v1/compliance/frameworks.
func (h *Handler) ListComplianceFrameworks(w http.ResponseWriter, r *http.Request) {
	gen := h.getComplianceGenerator()
	frameworks := gen.ListFrameworks()
	writeJSON(w, http.StatusOK, map[string]any{
		"data": frameworks,
		"meta": map[string]any{"count": len(frameworks)},
	})
}

// GenerateComplianceReport handles POST /v1/compliance/reports.
func (h *Handler) GenerateComplianceReport(w http.ResponseWriter, r *http.Request) {
	framework := r.URL.Query().Get("framework")
	if framework == "" {
		framework = "soc2"
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	var from, to time.Time
	var err error
	if fromStr != "" {
		from, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'from' timestamp")
			return
		}
	} else {
		from = time.Now().Add(-30 * 24 * time.Hour)
	}
	if toStr != "" {
		to, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid 'to' timestamp")
			return
		}
	} else {
		to = time.Now()
	}

	gen := h.getComplianceGenerator()
	wsID := callerWorkspaceID(r.Context())
	report, err := gen.GenerateReport(r.Context(), audit.ComplianceFramework(framework), from, to)
	if err != nil {
		slog.Error("failed to generate compliance report", "framework", framework, "error", err)
		writeError(w, http.StatusBadRequest, "failed to generate compliance report")
		return
	}

	// Filter evidence by workspace when RBAC is active
	if wsID != "" {
		filtered := make([]audit.EvidenceItem, 0, len(report.Evidence))
		for _, ev := range report.Evidence {
			if ws, ok := ev.Detail["workspace_id"].(string); !ok || ws == "" || ws == wsID {
				filtered = append(filtered, ev)
			}
		}
		report.Evidence = filtered
	}

	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=compliance-report.csv")
		if err := gen.ExportCSV(report, w); err != nil {
			slog.Error("failed to export compliance CSV", "error", err)
			writeError(w, http.StatusInternalServerError, "failed to export report")
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": report})
}
