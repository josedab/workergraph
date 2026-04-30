// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package normalize

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestStatusFromEventType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		eventType  string
		entityType string
		want       string
	}{
		{"job.succeeded", "job", string(domain.JobStatusSucceeded)},
		{"job.completed", "job", string(domain.JobStatusSucceeded)},
		{"job.failed", "job", string(domain.JobStatusFailed)},
		{"job.running", "job", string(domain.JobStatusRunning)},
		{"job.started", "job", string(domain.JobStatusRunning)},
		{"job.retry", "job", string(domain.JobStatusRetrying)},
		{"job.enqueued", "job", string(domain.JobStatusPending)},
		{"attempt.succeeded", "attempt", string(domain.AttemptStatusSucceeded)},
		{"attempt.completed", "attempt", string(domain.AttemptStatusSucceeded)},
		{"attempt.failed", "attempt", string(domain.AttemptStatusFailed)},
		{"attempt.retry", "attempt", string(domain.AttemptStatusRetrying)},
		{"attempt.started", "attempt", string(domain.AttemptStatusRunning)},
		{"unknown", "queue", ""},
	}

	for _, tt := range tests {
		t.Run(tt.eventType+"/"+tt.entityType, func(t *testing.T) {
			t.Parallel()
			got := statusFromEventType(tt.eventType, tt.entityType)
			if got != tt.want {
				t.Errorf("statusFromEventType(%q, %q) = %q, want %q", tt.eventType, tt.entityType, got, tt.want)
			}
		})
	}
}

func TestEndedAt(t *testing.T) {
	t.Parallel()
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	existing := time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		existing  time.Time
		eventType string
		wantZero  bool
		wantExist bool
	}{
		{"existing time preserved", existing, "job.running", false, true},
		{"failed event sets fallback", time.Time{}, "job.failed", false, false},
		{"succeeded event sets fallback", time.Time{}, "attempt.succeeded", false, false},
		{"completed event sets fallback", time.Time{}, "job.completed", false, false},
		{"running event returns zero", time.Time{}, "job.running", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := endedAt(tt.existing, tt.eventType, now)
			if tt.wantZero && !got.IsZero() {
				t.Errorf("expected zero time, got %v", got)
			}
			if tt.wantExist && got != existing.UTC() {
				t.Errorf("expected existing time, got %v", got)
			}
			if !tt.wantZero && !tt.wantExist && got.IsZero() {
				t.Error("expected non-zero time")
			}
		})
	}
}

func TestParseQueueStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		want domain.QueueStatus
	}{
		{"healthy", domain.QueueStatusHealthy},
		{"degraded", domain.QueueStatusDegraded},
		{"stalled", domain.QueueStatusStalled},
		{"invalid", domain.QueueStatusUnknown},
		{"", domain.QueueStatusUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			if got := parseQueueStatus(tt.raw); got != tt.want {
				t.Errorf("parseQueueStatus(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseJobStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		want domain.JobStatus
	}{
		{"pending", domain.JobStatusPending},
		{"running", domain.JobStatusRunning},
		{"succeeded", domain.JobStatusSucceeded},
		{"failed", domain.JobStatusFailed},
		{"retrying", domain.JobStatusRetrying},
		{"dead_lettered", domain.JobStatusDeadLettered},
		{"cancelled", domain.JobStatusCancelled},
		{"bogus", domain.JobStatusUnknownSourceState},
		{"", domain.JobStatusUnknownSourceState},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			if got := parseJobStatus(tt.raw); got != tt.want {
				t.Errorf("parseJobStatus(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseAttemptStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		want domain.AttemptStatus
	}{
		{"running", domain.AttemptStatusRunning},
		{"succeeded", domain.AttemptStatusSucceeded},
		{"failed", domain.AttemptStatusFailed},
		{"retrying", domain.AttemptStatusRetrying},
		{"bogus", domain.AttemptStatusRunning},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			if got := parseAttemptStatus(tt.raw); got != tt.want {
				t.Errorf("parseAttemptStatus(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseWorkerStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		want domain.WorkerStatus
	}{
		{"idle", domain.WorkerStatusIdle},
		{"busy", domain.WorkerStatusBusy},
		{"draining", domain.WorkerStatusDraining},
		{"offline", domain.WorkerStatusOffline},
		{"bogus", domain.WorkerStatusUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()
			if got := parseWorkerStatus(tt.raw); got != tt.want {
				t.Errorf("parseWorkerStatus(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestFloatMeta(t *testing.T) {
	t.Parallel()
	meta := map[string]interface{}{
		"f64": float64(1.5),
		"f32": float32(2.5),
		"i":   3,
		"i32": int32(4),
		"i64": int64(5),
		"str": "not a number",
	}

	if got := floatMeta(meta, "f64"); got != 1.5 {
		t.Errorf("float64: got %f", got)
	}
	if got := floatMeta(meta, "f32"); got != 2.5 {
		t.Errorf("float32: got %f", got)
	}
	if got := floatMeta(meta, "i"); got != 3.0 {
		t.Errorf("int: got %f", got)
	}
	if got := floatMeta(meta, "i32"); got != 4.0 {
		t.Errorf("int32: got %f", got)
	}
	if got := floatMeta(meta, "i64"); got != 5.0 {
		t.Errorf("int64: got %f", got)
	}
	if got := floatMeta(meta, "str"); got != 0 {
		t.Errorf("string: got %f", got)
	}
	if got := floatMeta(meta, "missing"); got != 0 {
		t.Errorf("missing: got %f", got)
	}
}

func TestIntMeta(t *testing.T) {
	t.Parallel()
	meta := map[string]interface{}{
		"i":   42,
		"i32": int32(43),
		"i64": int64(44),
		"f64": float64(45.9),
		"f32": float32(46.1),
		"str": "not a number",
	}

	if got := intMeta(meta, "i"); got != 42 {
		t.Errorf("int: got %d", got)
	}
	if got := intMeta(meta, "i32"); got != 43 {
		t.Errorf("int32: got %d", got)
	}
	if got := intMeta(meta, "i64"); got != 44 {
		t.Errorf("int64: got %d", got)
	}
	if got := intMeta(meta, "f64"); got != 45 {
		t.Errorf("float64: got %d", got)
	}
	if got := intMeta(meta, "f32"); got != 46 {
		t.Errorf("float32: got %d", got)
	}
	if got := intMeta(meta, "str"); got != 0 {
		t.Errorf("string: got %d", got)
	}
}

func TestTimeMeta(t *testing.T) {
	t.Parallel()
	now := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	meta := map[string]interface{}{
		"time_val":    now,
		"time_str":    now.Format(time.RFC3339),
		"invalid_str": "not-a-time",
		"int_val":     42,
	}

	if got := timeMeta(meta, "time_val"); !got.Equal(now) {
		t.Errorf("time.Time: got %v", got)
	}
	if got := timeMeta(meta, "time_str"); !got.Equal(now) {
		t.Errorf("string RFC3339: got %v", got)
	}
	if got := timeMeta(meta, "invalid_str"); !got.IsZero() {
		t.Errorf("invalid string: got %v", got)
	}
	if got := timeMeta(meta, "int_val"); !got.IsZero() {
		t.Errorf("int: got %v", got)
	}
	if got := timeMeta(meta, "missing"); !got.IsZero() {
		t.Errorf("missing: got %v", got)
	}
}

func TestStringSliceMeta(t *testing.T) {
	t.Parallel()
	meta := map[string]interface{}{
		"strings":    []string{"a", "b"},
		"interfaces": []interface{}{"c", "d", "", 42},
		"empty":      []interface{}{},
		"int":        42,
	}

	if got := stringSliceMeta(meta, "strings"); len(got) != 2 || got[0] != "a" {
		t.Errorf("[]string: got %v", got)
	}
	if got := stringSliceMeta(meta, "interfaces"); len(got) != 2 || got[0] != "c" {
		t.Errorf("[]interface{}: got %v", got)
	}
	if got := stringSliceMeta(meta, "empty"); got != nil {
		t.Errorf("empty slice: got %v", got)
	}
	if got := stringSliceMeta(meta, "int"); got != nil {
		t.Errorf("int: got %v", got)
	}
}

func TestCloneMap(t *testing.T) {
	t.Parallel()
	t.Run("nil input", func(t *testing.T) {
		if got := cloneMap(nil); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("deep copy", func(t *testing.T) {
		src := map[string]interface{}{"key": "value"}
		cloned := cloneMap(src)
		cloned["key"] = "modified"
		if src["key"] != "value" {
			t.Error("original map was modified")
		}
	})
}

func TestFirstString(t *testing.T) {
	t.Parallel()
	if got := firstString("", "", "c"); got != "c" {
		t.Errorf("got %q, want c", got)
	}
	if got := firstString("a", "b"); got != "a" {
		t.Errorf("got %q, want a", got)
	}
	if got := firstString("", ""); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestFirstFloat(t *testing.T) {
	t.Parallel()
	if got := firstFloat(0, 0, 3.14); got != 3.14 {
		t.Errorf("got %f, want 3.14", got)
	}
	if got := firstFloat(0, 0); got != 0 {
		t.Errorf("got %f, want 0", got)
	}
}

func TestFirstInt(t *testing.T) {
	t.Parallel()
	if got := firstInt(0, 0, 42); got != 42 {
		t.Errorf("got %d, want 42", got)
	}
	if got := firstInt(0, 0); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestFirstTime(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	if got := firstTime(time.Time{}, now); !got.Equal(now) {
		t.Errorf("got %v, want %v", got, now)
	}
	if got := firstTime(time.Time{}, time.Time{}); !got.IsZero() {
		t.Errorf("got %v, want zero", got)
	}
}

func TestFirstStringSlice(t *testing.T) {
	t.Parallel()
	if got := firstStringSlice(nil, []string{"a", "b"}); len(got) != 2 {
		t.Errorf("got %v, want [a b]", got)
	}
	if got := firstStringSlice(nil, nil); got != nil {
		t.Errorf("got %v, want nil", got)
	}
	// Verify deep copy
	src := []string{"x"}
	got := firstStringSlice(src)
	got[0] = "y"
	if src[0] != "x" {
		t.Error("original slice was modified")
	}
}

func TestFirstTechnology(t *testing.T) {
	t.Parallel()
	if got := firstTechnology("", domain.TechnologySidekiq); got != domain.TechnologySidekiq {
		t.Errorf("got %q", got)
	}
	if got := firstTechnology("", ""); got != domain.TechnologyGeneric {
		t.Errorf("got %q, want generic", got)
	}
}
