// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"math"
	"testing"
	"time"
)

func TestHoltWinters_Forecast(t *testing.T) {
	hw := DefaultHoltWinters()

	// Simulate a queue with gradual growth pattern
	data := make([]float64, 48)
	for i := range data {
		data[i] = 10 + float64(i)*0.5 + 3*math.Sin(float64(i)*math.Pi/12)
	}

	predictions, err := hw.Forecast(data, 12)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(predictions) != 12 {
		t.Fatalf("expected 12 predictions, got %d", len(predictions))
	}

	// Predictions should be positive and reasonable
	for i, p := range predictions {
		if p < 0 {
			t.Errorf("prediction %d is negative: %f", i, p)
		}
	}
}

func TestHoltWinters_MinimalData(t *testing.T) {
	hw := DefaultHoltWinters()

	_, err := hw.Forecast([]float64{5}, 10)
	if err == nil {
		t.Error("expected error with single data point")
	}

	predictions, err := hw.Forecast([]float64{5, 10}, 5)
	if err != nil {
		t.Fatalf("unexpected error with 2 points: %v", err)
	}
	if len(predictions) != 5 {
		t.Errorf("expected 5 predictions, got %d", len(predictions))
	}
}

func TestMAPE(t *testing.T) {
	actual := []float64{10, 20, 30}
	predicted := []float64{11, 19, 33}
	mape := MAPE(actual, predicted)
	if mape < 5 || mape > 15 {
		t.Errorf("expected MAPE between 5-15%%, got %f%%", mape)
	}

	// Empty case
	if MAPE(nil, nil) != 0 {
		t.Error("expected 0 for empty inputs")
	}
}

func TestForecastQueue(t *testing.T) {
	depths := make([]float64, 50)
	timestamps := make([]time.Time, 50)
	now := time.Now().UTC()
	for i := range depths {
		depths[i] = 10 + float64(i)*0.3
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	result, err := ForecastQueue("queue-1", depths, timestamps, 4*time.Hour, 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.QueueID != "queue-1" {
		t.Errorf("expected queue-1, got %s", result.QueueID)
	}
	if len(result.Points) == 0 {
		t.Error("expected forecast points")
	}
	for _, p := range result.Points {
		if p.UpperBound < p.Predicted {
			t.Errorf("upper bound should be >= predicted: %f < %f", p.UpperBound, p.Predicted)
		}
		if p.LowerBound > p.Predicted {
			t.Errorf("lower bound should be <= predicted: %f > %f", p.LowerBound, p.Predicted)
		}
	}
}

func TestForecastQueue_InsufficientData(t *testing.T) {
	_, err := ForecastQueue("q1", []float64{5}, nil, time.Hour, 0)
	if err == nil {
		t.Error("expected error with insufficient data")
	}
}

func TestGenerateScalingRecommendation(t *testing.T) {
	rec := GenerateScalingRecommendation("q1", 20, 100, 3, 10)
	if rec.RecommendedWorkers < 10 {
		t.Errorf("expected at least 10 recommended workers, got %d", rec.RecommendedWorkers)
	}

	rec2 := GenerateScalingRecommendation("q2", 5, 8, 10, 10)
	if rec2.RecommendedWorkers > 10 {
		t.Errorf("should not recommend more workers than current")
	}
}

func TestPredictSLOViolations_NoViolation(t *testing.T) {
	now := time.Now().UTC()
	depths := make([]float64, 30)
	timestamps := make([]time.Time, 30)
	for i := range depths {
		depths[i] = 5 + float64(i%3) // low, stable values
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	sloThresholds := map[string]float64{"max_backlog_depth": 1000}
	preds, err := PredictSLOViolations("q-1", depths, timestamps, sloThresholds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// With stable low data, no violations expected against a high threshold
	for _, p := range preds {
		if p.SLOMetric == "max_backlog_depth" {
			t.Errorf("unexpected backlog violation with stable low data")
		}
	}
}

func TestPredictSLOViolations_InsufficientData(t *testing.T) {
	preds, err := PredictSLOViolations("q-1", []float64{1}, nil, map[string]float64{"max_backlog_depth": 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(preds) != 0 {
		t.Errorf("expected no predictions with insufficient data, got %d", len(preds))
	}
}

func TestGenerateCapacityPlan(t *testing.T) {
	now := time.Now().UTC()
	depths := make([]float64, 30)
	timestamps := make([]time.Time, 30)
	for i := range depths {
		// Exponential-ish growth to ensure trend detection
		depths[i] = 10 * math.Pow(1.1, float64(i))
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	state := CapacityState{
		QueueDepth:     depths[len(depths)-1],
		WorkerCount:    5,
		AvgOccupancy:   0.7,
		ProcessingRate: 50,
	}

	plan, err := GenerateCapacityPlan("q-plan", depths, timestamps, state, map[string]float64{"max_backlog_depth": 100})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.QueueID != "q-plan" {
		t.Errorf("expected q-plan, got %s", plan.QueueID)
	}
	if plan.Forecast == nil {
		t.Error("expected forecast in capacity plan")
	}
	if plan.UtilizationTrend == "decreasing" {
		t.Errorf("expected non-decreasing trend for growing data, got %s", plan.UtilizationTrend)
	}
	if plan.Scaling.RecommendedWorkers < 1 {
		t.Error("expected at least 1 recommended worker")
	}
}

func TestGenerateCapacityPlan_InsufficientData(t *testing.T) {
	_, err := GenerateCapacityPlan("q-1", []float64{5}, nil, CapacityState{}, nil)
	if err == nil {
		t.Error("expected error with insufficient data")
	}
}
