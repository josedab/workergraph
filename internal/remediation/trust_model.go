// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import (
	"log/slog"
	"sync"
)

// progressiveTrust tracks consecutive successful remediations per incident
// type so that a dry-run playbook can be promoted to fully automated
// execution once it has proven itself reliable.
type progressiveTrust struct {
	mu        sync.Mutex
	successes map[string]int
	threshold int
}

// newProgressiveTrust creates a trust tracker. A threshold of zero or less
// disables auto-promotion (IsTrusted always reports false).
func newProgressiveTrust(threshold int) *progressiveTrust {
	return &progressiveTrust{
		successes: make(map[string]int),
		threshold: threshold,
	}
}

// RecordSuccess increments the consecutive success count for incidentType
// and logs when the promotion threshold is reached.
func (pt *progressiveTrust) RecordSuccess(incidentType string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.successes[incidentType]++
	count := pt.successes[incidentType]
	if pt.threshold > 0 && count >= pt.threshold {
		slog.Info("resolution_loop: trust threshold reached, auto-promotion eligible",
			"incident_type", incidentType,
			"successes", count,
		)
	}
}

// RecordFailure resets the consecutive success count for incidentType.
func (pt *progressiveTrust) RecordFailure(incidentType string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.successes[incidentType] = 0
}

// IsTrusted reports whether incidentType has met the promotion threshold.
func (pt *progressiveTrust) IsTrusted(incidentType string) bool {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	if pt.threshold <= 0 {
		return false
	}
	return pt.successes[incidentType] >= pt.threshold
}

// Stats returns a snapshot of consecutive success counts per incident type.
func (pt *progressiveTrust) Stats() map[string]int {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	result := make(map[string]int, len(pt.successes))
	for k, v := range pt.successes {
		result[k] = v
	}
	return result
}

// recordTrustSuccess records a successful remediation for the trust model.
func (rl *ResolutionLoop) recordTrustSuccess(incidentType string) {
	rl.trust.RecordSuccess(incidentType)
}

// recordTrustFailure resets the trust counter for an incident type.
func (rl *ResolutionLoop) recordTrustFailure(incidentType string) {
	rl.trust.RecordFailure(incidentType)
}

// IsTrusted returns true if the incident type has exceeded the trust threshold.
func (rl *ResolutionLoop) IsTrusted(incidentType string) bool {
	return rl.trust.IsTrusted(incidentType)
}

// TrustStats returns the progressive trust model statistics.
func (rl *ResolutionLoop) TrustStats() map[string]int {
	return rl.trust.Stats()
}
