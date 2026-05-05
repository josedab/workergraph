// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"
	"time"
)

// FatigueReport contains alert fatigue metrics for a team or workspace.
type FatigueReport struct {
	GeneratedAt     time.Time              `json:"generated_at"`
	AlertsPerHour   map[string]float64     `json:"alerts_per_hour"`
	SnoozeRate      map[string]float64     `json:"snooze_rate"`
	MTTRByAlertType map[string]string      `json:"mttr_by_alert_type"`
	TopNoisyAlerts  []NoisyAlert           `json:"top_noisy_alerts"`
	TeamBreakdown   map[string]TeamFatigue `json:"team_breakdown,omitempty"`
}

// NoisyAlert represents a frequently firing alert.
type NoisyAlert struct {
	Fingerprint string  `json:"fingerprint"`
	Count       int     `json:"count"`
	SnoozeRate  float64 `json:"snooze_rate"`
}

// TeamFatigue contains per-team fatigue metrics.
type TeamFatigue struct {
	Team          string  `json:"team"`
	AlertsPerHour float64 `json:"alerts_per_hour"`
	AckRate       float64 `json:"ack_rate"`
	SnoozeRate    float64 `json:"snooze_rate"`
	AvgMTTR       string  `json:"avg_mttr"`
}

// GetAlertFatigueReport handles GET /v1/alerts/fatigue/report.
func (h *Handler) GetAlertFatigueReport(w http.ResponseWriter, r *http.Request) {
	report := FatigueReport{
		GeneratedAt:     time.Now().UTC(),
		AlertsPerHour:   make(map[string]float64),
		SnoozeRate:      make(map[string]float64),
		MTTRByAlertType: make(map[string]string),
		TeamBreakdown:   make(map[string]TeamFatigue),
	}

	// Compute metrics from alert router state
	if h.alertRouter != nil {
		states := h.alertRouter.ListAlertStates()
		typeCounts := make(map[string]int)
		typeSnoozed := make(map[string]int)

		for _, state := range states {
			typeCounts[state.Fingerprint]++
			if state.Snoozed && state.SnoozeUntil.After(time.Now()) {
				typeSnoozed[state.Fingerprint]++
			}
		}

		for fp, count := range typeCounts {
			report.AlertsPerHour[fp] = float64(count)
			if snoozed, ok := typeSnoozed[fp]; ok && count > 0 {
				report.SnoozeRate[fp] = float64(snoozed) / float64(count)
			}
		}
	}

	// Add fingerprint library metrics for noisy alerts
	if h.fingerprintLib != nil {
		fps := h.fingerprintLib.ListFingerprints()
		for _, fp := range fps {
			total := fp.SuccessCount + fp.FailureCount
			if total > 2 {
				sr := 0.0
				if total > 0 {
					sr = float64(fp.FailureCount) / float64(total)
				}
				report.TopNoisyAlerts = append(report.TopNoisyAlerts, NoisyAlert{
					Fingerprint: fp.ID,
					Count:       total,
					SnoozeRate:  sr,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": report})
}
