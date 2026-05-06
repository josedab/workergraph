// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"log/slog"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// defaultMaxAttemptsPerHour is used when a caller configures a
// non-positive attempt limit.
const defaultMaxAttemptsPerHour = 3

// remediationCircuitBreaker limits how many remediation attempts an incident
// type may make within a rolling one-hour window, preventing a flapping
// incident from triggering an unbounded number of remediation actions.
type remediationCircuitBreaker struct {
	mu         sync.Mutex
	attempts   map[string][]time.Time
	maxPerHour int
}

// newRemediationCircuitBreaker creates a circuit breaker allowing up to
// maxPerHour attempts per incident type per rolling hour. A non-positive
// value falls back to defaultMaxAttemptsPerHour.
func newRemediationCircuitBreaker(maxPerHour int) *remediationCircuitBreaker {
	if maxPerHour <= 0 {
		maxPerHour = defaultMaxAttemptsPerHour
	}
	return &remediationCircuitBreaker{
		attempts:   make(map[string][]time.Time),
		maxPerHour: maxPerHour,
	}
}

// Allow reports whether another remediation attempt may proceed for
// incidentType, recording the attempt if permitted. It prunes attempts
// older than one hour before evaluating the limit.
func (cb *remediationCircuitBreaker) Allow(incidentType string) bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-1 * time.Hour)

	var recent []time.Time
	for _, t := range cb.attempts[incidentType] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	cb.attempts[incidentType] = recent

	if len(recent) >= cb.maxPerHour {
		slog.Warn("resolution_loop: circuit breaker tripped",
			"incident_type", incidentType,
			"attempts", len(recent),
			"max", cb.maxPerHour,
		)
		return false
	}

	cb.attempts[incidentType] = append(cb.attempts[incidentType], now)
	return true
}

// circuitBreakerAllows checks whether the resolution loop's circuit breaker
// permits another remediation attempt for the given incident type.
func (rl *ResolutionLoop) circuitBreakerAllows(incidentType string) bool {
	return rl.breaker.Allow(incidentType)
}

// severityToRisk maps an incident severity to the remediation plan risk
// level used for approval gating.
func severityToRisk(sev domain.IncidentSeverity) domain.RiskLevel {
	switch sev {
	case domain.IncidentSeveritySEV1:
		return domain.RiskLevelCritical
	case domain.IncidentSeveritySEV2:
		return domain.RiskLevelHigh
	case domain.IncidentSeveritySEV3:
		return domain.RiskLevelMedium
	default:
		return domain.RiskLevelLow
	}
}
