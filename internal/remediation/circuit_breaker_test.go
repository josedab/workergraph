// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import "testing"

func TestRemediationCircuitBreaker_AllowsUpToLimit(t *testing.T) {
	cb := newRemediationCircuitBreaker(2)

	if !cb.Allow("backlog_growth") {
		t.Fatal("expected first attempt to be allowed")
	}
	if !cb.Allow("backlog_growth") {
		t.Fatal("expected second attempt to be allowed")
	}
	if cb.Allow("backlog_growth") {
		t.Fatal("expected third attempt within the hour to be blocked")
	}
}

func TestRemediationCircuitBreaker_TracksIncidentTypesIndependently(t *testing.T) {
	cb := newRemediationCircuitBreaker(1)

	if !cb.Allow("backlog_growth") {
		t.Fatal("expected first backlog_growth attempt to be allowed")
	}
	if cb.Allow("backlog_growth") {
		t.Fatal("expected second backlog_growth attempt to be blocked")
	}
	if !cb.Allow("retry_storm") {
		t.Fatal("expected a different incident type to have its own budget")
	}
}

func TestRemediationCircuitBreaker_NonPositiveLimitFallsBackToDefault(t *testing.T) {
	cb := newRemediationCircuitBreaker(0)
	if cb.maxPerHour != defaultMaxAttemptsPerHour {
		t.Fatalf("expected default max of %d, got %d", defaultMaxAttemptsPerHour, cb.maxPerHour)
	}
}
