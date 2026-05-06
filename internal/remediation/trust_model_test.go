// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import "testing"

func TestProgressiveTrust_PromotesAfterThreshold(t *testing.T) {
	pt := newProgressiveTrust(3)

	if pt.IsTrusted("backlog_growth") {
		t.Fatal("expected incident type to start untrusted")
	}

	pt.RecordSuccess("backlog_growth")
	pt.RecordSuccess("backlog_growth")
	if pt.IsTrusted("backlog_growth") {
		t.Fatal("expected incident type to remain untrusted below threshold")
	}

	pt.RecordSuccess("backlog_growth")
	if !pt.IsTrusted("backlog_growth") {
		t.Fatal("expected incident type to be trusted at threshold")
	}
	if got := pt.Stats()["backlog_growth"]; got != 3 {
		t.Fatalf("expected 3 recorded successes, got %d", got)
	}
}

func TestProgressiveTrust_FailureResetsCounter(t *testing.T) {
	pt := newProgressiveTrust(2)

	pt.RecordSuccess("retry_storm")
	pt.RecordFailure("retry_storm")

	if pt.IsTrusted("retry_storm") {
		t.Fatal("expected trust to reset after a failure")
	}
	if got := pt.Stats()["retry_storm"]; got != 0 {
		t.Fatalf("expected counter reset to 0, got %d", got)
	}
}

func TestProgressiveTrust_ZeroThresholdNeverTrusts(t *testing.T) {
	pt := newProgressiveTrust(0)

	for i := 0; i < 10; i++ {
		pt.RecordSuccess("backlog_growth")
	}

	if pt.IsTrusted("backlog_growth") {
		t.Fatal("expected a zero threshold to disable auto-promotion")
	}
}
