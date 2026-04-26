package domain

import (
	"testing"
	"time"
)

func TestMaintenanceWindowIsActive(t *testing.T) {
	t.Parallel()
	start := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	end := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)
	mw := MaintenanceWindow{StartTime: start, EndTime: end}

	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before", start.Add(-time.Hour), false},
		{"at start", start, true},
		{"during", start.Add(time.Hour), true},
		{"at end", end, false},
		{"after", end.Add(time.Hour), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mw.IsActive(tt.now); got != tt.want {
				t.Errorf("IsActive(%v) = %v, want %v", tt.now, got, tt.want)
			}
		})
	}
}

func TestMaintenanceWindowCoversQueue(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		mw          MaintenanceWindow
		queueID     string
		environment string
		want        bool
	}{
		{
			"empty QueueIDs and Environments matches all",
			MaintenanceWindow{},
			"any-queue", "prod", true,
		},
		{
			"specific QueueIDs matches",
			MaintenanceWindow{QueueIDs: []string{"q1", "q2"}},
			"q1", "prod", true,
		},
		{
			"specific QueueIDs no match",
			MaintenanceWindow{QueueIDs: []string{"q1", "q2"}},
			"q3", "prod", false,
		},
		{
			"specific Environments matches",
			MaintenanceWindow{Environments: []string{"prod", "staging"}},
			"any", "prod", true,
		},
		{
			"specific Environments no match",
			MaintenanceWindow{Environments: []string{"prod"}},
			"any", "dev", false,
		},
		{
			"AND logic: both must match",
			MaintenanceWindow{QueueIDs: []string{"q1"}, Environments: []string{"prod"}},
			"q1", "prod", true,
		},
		{
			"AND logic: queue matches but env doesn't",
			MaintenanceWindow{QueueIDs: []string{"q1"}, Environments: []string{"prod"}},
			"q1", "dev", false,
		},
		{
			"AND logic: env matches but queue doesn't",
			MaintenanceWindow{QueueIDs: []string{"q1"}, Environments: []string{"prod"}},
			"q2", "prod", false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.mw.CoversQueue(tt.queueID, tt.environment); got != tt.want {
				t.Errorf("CoversQueue(%q, %q) = %v, want %v", tt.queueID, tt.environment, got, tt.want)
			}
		})
	}
}

func TestSLOStatusFunction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		remaining, total float64
		want             string
	}{
		{10, 10, "green"},
		{6, 10, "green"},
		{5, 10, "yellow"},
		{3, 10, "yellow"},
		{2, 10, "red"},
		{1, 10, "red"},
		{0, 10, "red"},
		{-1, 10, "red"},
		{5, 0, "unknown"},
		{0, 0, "unknown"},
		{5, -5, "unknown"},
	}
	for _, tt := range tests {
		got := SLOStatus(tt.remaining, tt.total)
		if got != tt.want {
			t.Errorf("SLOStatus(%f, %f) = %q, want %q", tt.remaining, tt.total, got, tt.want)
		}
	}
}

func TestEnumValid(t *testing.T) {
	t.Parallel()
	t.Run("QueueStatus", func(t *testing.T) {
		valid := []QueueStatus{QueueStatusHealthy, QueueStatusDegraded, QueueStatusStalled, QueueStatusUnknown, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if QueueStatus("bad").Valid() {
			t.Error("invalid QueueStatus should not be valid")
		}
	})

	t.Run("JobStatus", func(t *testing.T) {
		valid := []JobStatus{JobStatusPending, JobStatusScheduled, JobStatusRunning, JobStatusBlocked,
			JobStatusRetrying, JobStatusSucceeded, JobStatusFailed, JobStatusDeadLettered,
			JobStatusCancelled, JobStatusUnknownSourceState, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if JobStatus("invalid").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("AttemptStatus", func(t *testing.T) {
		valid := []AttemptStatus{AttemptStatusRunning, AttemptStatusSucceeded, AttemptStatusFailed, AttemptStatusRetrying, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if AttemptStatus("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("WorkerStatus", func(t *testing.T) {
		valid := []WorkerStatus{WorkerStatusIdle, WorkerStatusBusy, WorkerStatusDraining, WorkerStatusOffline, WorkerStatusUnknown, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if WorkerStatus("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("WorkerPoolStatus", func(t *testing.T) {
		valid := []WorkerPoolStatus{WorkerPoolStatusHealthy, WorkerPoolStatusDegraded, WorkerPoolStatusScaling, WorkerPoolStatusOffline, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if WorkerPoolStatus("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("IncidentType", func(t *testing.T) {
		valid := []IncidentType{IncidentTypeBacklogGrowth, IncidentTypeRetryStorm, IncidentTypeStalledQueue,
			IncidentTypeHeartbeatGap, IncidentTypeDeadLetterSurge, IncidentTypeDeployCorrelation,
			IncidentTypeDependencyFailure, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if IncidentType("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("IncidentSeverity", func(t *testing.T) {
		valid := []IncidentSeverity{IncidentSeveritySEV1, IncidentSeveritySEV2, IncidentSeveritySEV3,
			IncidentSeveritySEV4, IncidentSeveritySEV5, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if IncidentSeverity("sev99").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("IncidentStatus", func(t *testing.T) {
		valid := []IncidentStatus{IncidentStatusActive, IncidentStatusInvestigating, IncidentStatusMitigating,
			IncidentStatusResolved, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if IncidentStatus("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("RiskLevel", func(t *testing.T) {
		valid := []RiskLevel{RiskLevelLow, RiskLevelMedium, RiskLevelHigh, RiskLevelCritical, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if RiskLevel("extreme").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("ApprovalMode", func(t *testing.T) {
		valid := []ApprovalMode{ApprovalModeAutoApprove, ApprovalModeRequireOperator, ApprovalModeRequireOwner,
			ApprovalModeRequireAdmin, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if ApprovalMode("x").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("Role", func(t *testing.T) {
		valid := []Role{RoleViewer, RoleOperator, RoleApprover, RoleAdmin, RoleAdapterManager, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if Role("superuser").Valid() {
			t.Error("invalid should not be valid")
		}
	})

	t.Run("Technology", func(t *testing.T) {
		valid := []Technology{TechnologySidekiq, TechnologyCelery, TechnologyBullMQ, TechnologyTemporal,
			TechnologySQS, TechnologyKafka, TechnologyKubernetesJob, TechnologyGeneric, ""}
		for _, v := range valid {
			if !v.Valid() {
				t.Errorf("%q should be valid", v)
			}
		}
		if Technology("rabbitmq").Valid() {
			t.Error("invalid should not be valid")
		}
	})
}
