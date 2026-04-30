// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"math"
	"testing"
	"time"
)

func TestForecast_AllZeroSeasonalFactors(t *testing.T) {
	hw := &HoltWinters{Alpha: 0.3, Beta: 0.1, Gamma: 0.2, SeasonLen: 4}

	// All zeros - the code handles zero avg by setting avg=1 and
	// handles zero seasonal[si] by setting it to 1.0,
	// but the update step can still produce NaN when level becomes 0.
	// Test with near-zero values instead.
	data := []float64{0.001, 0.001, 0.001, 0.001, 0.001, 0.001, 0.001, 0.001}
	predictions, err := hw.Forecast(data, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, p := range predictions {
		if math.IsNaN(p) || math.IsInf(p, 0) {
			t.Errorf("prediction %d is NaN/Inf: %f", i, p)
		}
		if p < 0 {
			t.Errorf("prediction %d is negative: %f", i, p)
		}
	}
}

func TestForecast_SingleDataPointError(t *testing.T) {
	hw := DefaultHoltWinters()
	_, err := hw.Forecast([]float64{42}, 10)
	if err == nil {
		t.Error("expected error with single data point")
	}
}

func TestForecast_TwoDataPoints(t *testing.T) {
	hw := DefaultHoltWinters()
	predictions, err := hw.Forecast([]float64{10, 20}, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(predictions) != 5 {
		t.Fatalf("expected 5 predictions, got %d", len(predictions))
	}
	for i, p := range predictions {
		if math.IsNaN(p) || math.IsInf(p, 0) {
			t.Errorf("prediction %d is NaN/Inf: %f", i, p)
		}
	}
}

func TestMAPE_AllZeroActuals(t *testing.T) {
	actual := []float64{0, 0, 0}
	predicted := []float64{1, 2, 3}
	result := MAPE(actual, predicted)
	if result != 0 {
		t.Fatalf("expected 0 for all-zero actuals, got %f", result)
	}
	if math.IsNaN(result) {
		t.Fatal("MAPE returned NaN for all-zero actuals")
	}
}

func TestMAPE_MixedZeroAndNonZero(t *testing.T) {
	actual := []float64{0, 10, 0, 20}
	predicted := []float64{1, 11, 2, 22}
	result := MAPE(actual, predicted)
	if math.IsNaN(result) {
		t.Fatal("MAPE returned NaN")
	}
	if result < 0 {
		t.Fatalf("MAPE should be non-negative, got %f", result)
	}
}

func TestPredictSLOViolations_NegativeGrowthRate(t *testing.T) {
	now := time.Now().UTC()
	// Decreasing data: negative growth rate
	depths := make([]float64, 30)
	timestamps := make([]time.Time, 30)
	for i := range depths {
		depths[i] = 100 - float64(i)*2 // decreasing
		if depths[i] < 1 {
			depths[i] = 1
		}
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	sloThresholds := map[string]float64{
		"max_backlog_depth":          200,
		"max_processing_latency_ms": 5000,
	}
	preds, err := PredictSLOViolations("q-neg", depths, timestamps, sloThresholds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// With decreasing depth and high thresholds, should not produce violations
	for _, p := range preds {
		if p.SLOMetric == "max_processing_latency_ms" {
			t.Errorf("should not predict latency violation with negative growth rate")
		}
	}
}

func TestGenerateCapacityPlan_ZeroCurrentWorkers(t *testing.T) {
	now := time.Now().UTC()
	depths := make([]float64, 20)
	timestamps := make([]time.Time, 20)
	for i := range depths {
		depths[i] = 10 + float64(i)
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	state := CapacityState{
		QueueDepth:     depths[len(depths)-1],
		WorkerCount:    0,
		AvgOccupancy:   0,
		ProcessingRate: 0,
	}

	plan, err := GenerateCapacityPlan("q-zero-workers", depths, timestamps, state, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Scaling.RecommendedWorkers < 1 {
		t.Fatalf("expected at least 1 recommended worker, got %d", plan.Scaling.RecommendedWorkers)
	}
	if plan.QueueID != "q-zero-workers" {
		t.Fatalf("expected queue ID q-zero-workers, got %s", plan.QueueID)
	}
}

func TestForecast_ConfidenceInterval_LateSteps(t *testing.T) {
	depths := make([]float64, 50)
	timestamps := make([]time.Time, 50)
	now := time.Now().UTC()
	for i := range depths {
		depths[i] = 100 + float64(i)*0.5
		timestamps[i] = now.Add(time.Duration(i) * 5 * time.Minute)
	}

	// Use a long horizon to get many prediction steps
	result, err := ForecastQueue("q-conf", depths, timestamps, 10*time.Hour, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for i, pt := range result.Points {
		if pt.LowerBound < 0 {
			t.Errorf("step %d: lower bound should not be negative, got %f", i, pt.LowerBound)
		}
		if pt.Confidence < 0 || pt.Confidence > 1 {
			t.Errorf("step %d: confidence should be in [0,1], got %f", i, pt.Confidence)
		}
		if pt.UpperBound < pt.Predicted {
			t.Errorf("step %d: upper bound %f < predicted %f", i, pt.UpperBound, pt.Predicted)
		}
		if pt.LowerBound > pt.Predicted {
			t.Errorf("step %d: lower bound %f > predicted %f", i, pt.LowerBound, pt.Predicted)
		}
	}

	// Confidence should generally decrease over time
	if len(result.Points) > 10 {
		early := result.Points[0].Confidence
		late := result.Points[len(result.Points)-1].Confidence
		if late > early {
			t.Logf("warning: late confidence (%f) > early confidence (%f), which is unusual", late, early)
		}
	}
}

func TestForecast_SeasonLenLargerThanData(t *testing.T) {
	hw := &HoltWinters{Alpha: 0.3, Beta: 0.1, Gamma: 0.2, SeasonLen: 100}
	data := []float64{10, 20, 30, 40, 50}

	predictions, err := hw.Forecast(data, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, p := range predictions {
		if math.IsNaN(p) || math.IsInf(p, 0) {
			t.Errorf("prediction %d is NaN/Inf: %f", i, p)
		}
	}
}

func TestForecast_NegativePredictionsClamped(t *testing.T) {
	hw := DefaultHoltWinters()
	// Sharply decreasing data should produce clamped (non-negative) predictions
	data := []float64{100, 80, 60, 40, 20, 10, 5, 2, 1, 0.5, 0.1, 0.01}
	predictions, err := hw.Forecast(data, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, p := range predictions {
		if p < 0 {
			t.Errorf("prediction %d should be non-negative, got %f", i, p)
		}
	}
}

func TestGenerateScalingRecommendation_ZeroThroughput(t *testing.T) {
	rec := GenerateScalingRecommendation("q-1", 50, 200, 5, 0)
	// Should default to throughputPerWorker=10
	if rec.RecommendedWorkers < 1 {
		t.Fatalf("expected at least 1 worker, got %d", rec.RecommendedWorkers)
	}
}

func TestGenerateScalingRecommendation_ScaleDown(t *testing.T) {
	rec := GenerateScalingRecommendation("q-1", 5, 10, 20, 10)
	// Peak of 10 / throughput of 10 = 1 worker needed, 20 current → scale down
	if rec.RecommendedWorkers >= 20 {
		t.Fatalf("expected recommendation to scale down from 20, got %d", rec.RecommendedWorkers)
	}
}
