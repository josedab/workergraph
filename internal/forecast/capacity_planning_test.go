// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"testing"
	"time"
)

func TestPredictWorkerRequirements(t *testing.T) {
	now := time.Now().UTC()
	depths := make([]float64, 24)
	timestamps := make([]time.Time, 24)
	for i := range depths {
		depths[i] = float64(10 + i*5)
		timestamps[i] = now.Add(time.Duration(-24+i) * time.Hour)
	}

	plan, err := PredictWorkerRequirements("q-test", depths, timestamps, 5, 10.0, 5*time.Minute)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.QueueID != "q-test" {
		t.Errorf("expected q-test, got %s", plan.QueueID)
	}
	if len(plan.Recommendations) == 0 {
		t.Fatal("expected recommendations")
	}
	for _, r := range plan.Recommendations {
		if r.RequiredWorkers <= 0 {
			t.Errorf("window %s: expected positive worker count, got %d", r.Window, r.RequiredWorkers)
		}
	}
}

func TestGenerateHPARecommendation(t *testing.T) {
	depths := []float64{10, 20, 50, 80, 30, 15}
	rec := GenerateHPARecommendation("q-hpa", depths, 5, 10.0, 5*time.Minute)

	if rec.MinReplicas < 1 {
		t.Errorf("expected min replicas >= 1, got %d", rec.MinReplicas)
	}
	if rec.MaxReplicas <= rec.MinReplicas {
		t.Errorf("expected max > min replicas: max=%d, min=%d", rec.MaxReplicas, rec.MinReplicas)
	}
	if rec.TargetUtilization != 70 {
		t.Errorf("expected 70%% target util, got %d", rec.TargetUtilization)
	}
	if rec.CustomMetric == "" {
		t.Error("expected custom metric to be set")
	}
}

func TestComputeDrainTimeSLO(t *testing.T) {
	// 100 items, 5 workers, 10 items/min/worker = 2 minutes drain
	slo := ComputeDrainTimeSLO("q-slo", 100, 5, 10.0, 5*time.Minute)
	if !slo.Compliant {
		t.Error("expected compliant (2min < 5min target)")
	}

	// 500 items, 1 worker, 10 items/min = 50 minutes drain
	slo2 := ComputeDrainTimeSLO("q-slo2", 500, 1, 10.0, 5*time.Minute)
	if slo2.Compliant {
		t.Error("expected non-compliant (50min > 5min target)")
	}
}
