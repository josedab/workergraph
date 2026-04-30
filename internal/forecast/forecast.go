// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package forecast provides queue drain time prediction and backlog forecasting.
package forecast

import (
	"fmt"
	"math"
	"time"
)

// ForecastPoint is a single prediction in the forecast series.
type ForecastPoint struct {
	Timestamp  time.Time `json:"timestamp"`
	Predicted  float64   `json:"predicted"`
	UpperBound float64   `json:"upper_bound"`
	LowerBound float64   `json:"lower_bound"`
	Confidence float64   `json:"confidence"`
}

// ForecastResult contains the full forecast output.
type ForecastResult struct {
	QueueID         string          `json:"queue_id"`
	Points          []ForecastPoint `json:"points"`
	MAPE            float64         `json:"mape"`
	Recommendation  string          `json:"recommendation"`
	AlertThreshold  float64         `json:"alert_threshold,omitempty"`
	ExceedsAt       *time.Time      `json:"exceeds_at,omitempty"`
	GeneratedAt     time.Time       `json:"generated_at"`
}

// ScalingRecommendation provides capacity planning advice.
type ScalingRecommendation struct {
	QueueID            string  `json:"queue_id"`
	CurrentDepth       float64 `json:"current_depth"`
	PredictedPeakDepth float64 `json:"predicted_peak_depth"`
	CurrentWorkers     int     `json:"current_workers"`
	RecommendedWorkers int     `json:"recommended_workers"`
	Reason             string  `json:"reason"`
}

// HoltWinters implements triple exponential smoothing for seasonal time series.
type HoltWinters struct {
	Alpha      float64 // level smoothing (0-1)
	Beta       float64 // trend smoothing (0-1)
	Gamma      float64 // seasonal smoothing (0-1)
	SeasonLen  int     // season length in data points
}

// DefaultHoltWinters returns a Holt-Winters model with sensible defaults.
func DefaultHoltWinters() *HoltWinters {
	return &HoltWinters{
		Alpha:     0.3,
		Beta:      0.1,
		Gamma:     0.2,
		SeasonLen: 24, // 24 data points per season (1 hour of 2.5min samples)
	}
}

// Forecast predicts future values using Holt-Winters exponential smoothing.
func (hw *HoltWinters) Forecast(data []float64, horizon int) ([]float64, error) {
	n := len(data)
	if n < 2 {
		return nil, fmt.Errorf("forecast: need at least 2 data points, got %d", n)
	}

	seasonLen := hw.SeasonLen
	if seasonLen <= 0 {
		seasonLen = 1
	}
	if seasonLen > n {
		seasonLen = 1
	}

	// Initialize components
	level := data[0]
	trend := 0.0
	if n > 1 {
		trend = (data[n-1] - data[0]) / float64(n-1)
	}

	seasonal := make([]float64, seasonLen)
	if seasonLen > 1 {
		avg := mean(data[:minInt(seasonLen, n)])
		if avg == 0 {
			avg = 1
		}
		for i := 0; i < seasonLen && i < n; i++ {
			seasonal[i] = data[i] / avg
		}
		for i := len(data); i < seasonLen; i++ {
			seasonal[i] = 1.0
		}
	} else {
		seasonal[0] = 1.0
	}

	// Apply Holt-Winters update
	for i := 0; i < n; i++ {
		si := i % seasonLen
		prevLevel := level
		if seasonal[si] == 0 {
			seasonal[si] = 1.0
		}
		level = hw.Alpha*(data[i]/seasonal[si]) + (1-hw.Alpha)*(prevLevel+trend)
		trend = hw.Beta*(level-prevLevel) + (1-hw.Beta)*trend
		seasonal[si] = hw.Gamma*(data[i]/level) + (1-hw.Gamma)*seasonal[si]
	}

	// Generate forecast
	predictions := make([]float64, horizon)
	for i := 0; i < horizon; i++ {
		si := (n + i) % seasonLen
		pred := (level + float64(i+1)*trend) * seasonal[si]
		if pred < 0 {
			pred = 0
		}
		predictions[i] = pred
	}

	return predictions, nil
}

// MAPE calculates the Mean Absolute Percentage Error between actual and predicted.
func MAPE(actual, predicted []float64) float64 {
	if len(actual) == 0 || len(predicted) == 0 {
		return 0
	}
	n := minInt(len(actual), len(predicted))
	totalError := 0.0
	count := 0
	for i := 0; i < n; i++ {
		if actual[i] != 0 {
			totalError += math.Abs((actual[i] - predicted[i]) / actual[i])
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return (totalError / float64(count)) * 100
}

// ForecastQueue produces a forecast for a queue given its historical depth data.
func ForecastQueue(queueID string, depths []float64, timestamps []time.Time, horizon time.Duration, alertThreshold float64) (*ForecastResult, error) {
	if len(depths) < 2 {
		return nil, fmt.Errorf("forecast: insufficient data points for queue %s", queueID)
	}

	hw := DefaultHoltWinters()
	if len(depths) < hw.SeasonLen {
		hw.SeasonLen = 1
	}

	// Determine resolution from timestamps
	resolution := 5 * time.Minute
	if len(timestamps) > 1 {
		resolution = timestamps[1].Sub(timestamps[0])
		if resolution <= 0 {
			resolution = 5 * time.Minute
		}
	}

	horizonPoints := int(horizon / resolution)
	if horizonPoints <= 0 {
		horizonPoints = 1
	}
	if horizonPoints > 1000 {
		horizonPoints = 1000
	}

	predictions, err := hw.Forecast(depths, horizonPoints)
	if err != nil {
		return nil, err
	}

	// Cross-validate MAPE using last 20% of data
	mape := 0.0
	splitIdx := len(depths) * 4 / 5
	if splitIdx > 2 {
		trainData := depths[:splitIdx]
		testData := depths[splitIdx:]
		testPred, err := hw.Forecast(trainData, len(testData))
		if err == nil {
			mape = MAPE(testData, testPred)
		}
	}

	// Compute confidence intervals
	stdDev := computeStdDev(depths)
	points := make([]ForecastPoint, len(predictions))
	lastTime := time.Now().UTC()
	if len(timestamps) > 0 {
		lastTime = timestamps[len(timestamps)-1]
	}

	var exceedsAt *time.Time
	for i, pred := range predictions {
		t := lastTime.Add(time.Duration(i+1) * resolution)
		widening := 1.0 + float64(i)*0.05 // uncertainty grows over time
		interval := stdDev * widening * 1.96
		conf := math.Max(0.1, 1.0-float64(i)*0.02)

		points[i] = ForecastPoint{
			Timestamp:  t,
			Predicted:  math.Round(pred*100) / 100,
			UpperBound: math.Round((pred+interval)*100) / 100,
			LowerBound: math.Max(0, math.Round((pred-interval)*100)/100),
			Confidence: math.Round(conf*100) / 100,
		}

		if alertThreshold > 0 && pred > alertThreshold && exceedsAt == nil {
			exceedsTime := t
			exceedsAt = &exceedsTime
		}
	}

	recommendation := "Queue depth is within normal parameters."
	if len(predictions) > 0 {
		peak := maxFloat(predictions)
		current := depths[len(depths)-1]
		if peak > current*2 {
			recommendation = fmt.Sprintf("Queue depth predicted to peak at %.0f (%.0fx current). Consider scaling workers.", peak, peak/current)
		} else if peak > current*1.5 {
			recommendation = fmt.Sprintf("Moderate growth expected. Peak depth: %.0f.", peak)
		}
	}

	return &ForecastResult{
		QueueID:        queueID,
		Points:         points,
		MAPE:           math.Round(mape*100) / 100,
		Recommendation: recommendation,
		AlertThreshold: alertThreshold,
		ExceedsAt:      exceedsAt,
		GeneratedAt:    time.Now().UTC(),
	}, nil
}

// GenerateScalingRecommendation computes worker scaling advice.
func GenerateScalingRecommendation(queueID string, currentDepth float64, peakPredicted float64, currentWorkers int, throughputPerWorker float64) ScalingRecommendation {
	if throughputPerWorker <= 0 {
		throughputPerWorker = 10
	}
	needed := int(math.Ceil(peakPredicted / throughputPerWorker))
	if needed < 1 {
		needed = 1
	}

	reason := "Current capacity is sufficient."
	if needed > currentWorkers {
		reason = fmt.Sprintf("Scale up from %d to %d workers to handle predicted peak of %.0f items.", currentWorkers, needed, peakPredicted)
	} else if needed < currentWorkers/2 && currentWorkers > 2 {
		reason = fmt.Sprintf("Consider scaling down from %d to %d workers to reduce cost.", currentWorkers, needed)
	}

	return ScalingRecommendation{
		QueueID:            queueID,
		CurrentDepth:       currentDepth,
		PredictedPeakDepth: peakPredicted,
		CurrentWorkers:     currentWorkers,
		RecommendedWorkers: needed,
		Reason:             reason,
	}
}

// SLOViolationPrediction represents a predicted SLO violation.
type SLOViolationPrediction struct {
	QueueID           string     `json:"queue_id"`
	SLOMetric         string     `json:"slo_metric"`
	SLOThreshold      float64    `json:"slo_threshold"`
	PredictedValue    float64    `json:"predicted_value"`
	ViolationProb     float64    `json:"violation_probability"`
	PredictedAt       *time.Time `json:"predicted_at,omitempty"`
	TimeToViolation   string     `json:"time_to_violation,omitempty"`
	Severity          string     `json:"severity"`
	Recommendation    string     `json:"recommendation"`
}

// PredictSLOViolations checks forecast results against SLO thresholds and returns
// predicted violations with confidence levels.
func PredictSLOViolations(queueID string, depths []float64, timestamps []time.Time, sloThresholds map[string]float64) ([]SLOViolationPrediction, error) {
	if len(depths) < 2 {
		return nil, nil
	}

	var predictions []SLOViolationPrediction

	// Forecast queue depth
	forecast, err := ForecastQueue(queueID, depths, timestamps, 2*time.Hour, 0)
	if err != nil {
		return nil, err
	}

	// Check backlog depth SLO
	if threshold, ok := sloThresholds["max_backlog_depth"]; ok {
		pred := checkThresholdViolation(forecast.Points, threshold)
		if pred != nil {
			pred.QueueID = queueID
			pred.SLOMetric = "max_backlog_depth"
			pred.SLOThreshold = threshold
			predictions = append(predictions, *pred)
		}
	}

	// Compute latency proxy from depth growth rate
	if threshold, ok := sloThresholds["max_processing_latency_ms"]; ok {
		if len(depths) >= 3 {
			growthRate := (depths[len(depths)-1] - depths[len(depths)-3]) / 3.0
			if growthRate > 0 {
				// Estimate latency increase proportional to backlog growth
				currentLatency := depths[len(depths)-1] * 100 // rough proxy: 100ms per item
				predictedLatency := currentLatency + growthRate*100*12 // 1 hour projection
				if predictedLatency > threshold {
					violationProb := math.Min(0.95, 0.5+growthRate/10)
					eta := time.Now().UTC().Add(time.Duration((threshold-currentLatency)/(growthRate*100)) * 5 * time.Minute)
					ttv := time.Until(eta).Round(time.Minute).String()
					severity := "warning"
					if violationProb > 0.8 {
						severity = "critical"
					}
					predictions = append(predictions, SLOViolationPrediction{
						QueueID:         queueID,
						SLOMetric:       "max_processing_latency_ms",
						SLOThreshold:    threshold,
						PredictedValue:  math.Round(predictedLatency*100) / 100,
						ViolationProb:   math.Round(violationProb*100) / 100,
						PredictedAt:     &eta,
						TimeToViolation: ttv,
						Severity:        severity,
						Recommendation:  fmt.Sprintf("Processing latency projected to reach %.0fms (threshold: %.0fms). Scale workers to increase throughput.", predictedLatency, threshold),
					})
				}
			}
		}
	}

	return predictions, nil
}

func checkThresholdViolation(points []ForecastPoint, threshold float64) *SLOViolationPrediction {
	for _, pt := range points {
		if pt.Predicted > threshold {
			ttv := time.Until(pt.Timestamp).Round(time.Minute).String()
			prob := pt.Confidence
			// Upper bound also exceeds: higher probability
			if pt.UpperBound > threshold {
				prob = math.Min(0.99, prob+0.15)
			}
			severity := "warning"
			if prob > 0.8 {
				severity = "critical"
			} else if prob < 0.5 {
				severity = "info"
			}
			return &SLOViolationPrediction{
				PredictedValue:  pt.Predicted,
				ViolationProb:   math.Round(prob*100) / 100,
				PredictedAt:     &pt.Timestamp,
				TimeToViolation: ttv,
				Severity:        severity,
				Recommendation:  fmt.Sprintf("Backlog predicted to reach %.0f at %s (threshold: %.0f). Consider proactive scaling.", pt.Predicted, pt.Timestamp.Format("15:04"), threshold),
			}
		}
	}
	return nil
}

// CapacityPlan provides comprehensive capacity planning for a queue.
type CapacityPlan struct {
	QueueID            string                `json:"queue_id"`
	CurrentState       CapacityState         `json:"current_state"`
	Forecast           *ForecastResult       `json:"forecast"`
	Scaling            ScalingRecommendation `json:"scaling"`
	SLOPredictions     []SLOViolationPrediction `json:"slo_predictions,omitempty"`
	UtilizationTrend   string                `json:"utilization_trend"`
	CostImpact         string                `json:"cost_impact"`
	GeneratedAt        time.Time             `json:"generated_at"`
}

// CapacityState captures the current operational state.
type CapacityState struct {
	QueueDepth       float64 `json:"queue_depth"`
	WorkerCount      int     `json:"worker_count"`
	AvgOccupancy     float64 `json:"avg_occupancy"`
	ProcessingRate   float64 `json:"processing_rate_per_min"`
	RetryRate        float64 `json:"retry_rate"`
}

// GenerateCapacityPlan creates a comprehensive capacity plan for a queue.
func GenerateCapacityPlan(queueID string, depths []float64, timestamps []time.Time, state CapacityState, sloThresholds map[string]float64) (*CapacityPlan, error) {
	if len(depths) < 2 {
		return nil, fmt.Errorf("capacity_plan: insufficient data for queue %s", queueID)
	}

	// Generate forecast
	forecast, err := ForecastQueue(queueID, depths, timestamps, 2*time.Hour, 0)
	if err != nil {
		return nil, err
	}

	// Compute peak predicted depth
	peakDepth := 0.0
	for _, pt := range forecast.Points {
		if pt.Predicted > peakDepth {
			peakDepth = pt.Predicted
		}
	}

	// Compute throughput per worker
	throughputPerWorker := 10.0
	if state.WorkerCount > 0 && state.ProcessingRate > 0 {
		throughputPerWorker = state.ProcessingRate / float64(state.WorkerCount)
	}

	scaling := GenerateScalingRecommendation(queueID, state.QueueDepth, peakDepth, state.WorkerCount, throughputPerWorker)

	// Predict SLO violations
	sloPredictions, _ := PredictSLOViolations(queueID, depths, timestamps, sloThresholds)

	// Determine utilization trend
	trend := "stable"
	if len(depths) >= 6 {
		recent := mean(depths[len(depths)-3:])
		earlier := mean(depths[len(depths)-6 : len(depths)-3])
		if earlier > 0 {
			change := (recent - earlier) / earlier
			if change > 0.2 {
				trend = "increasing"
			} else if change < -0.2 {
				trend = "decreasing"
			}
		}
	}

	// Cost impact assessment
	costImpact := "No scaling change needed."
	if scaling.RecommendedWorkers > state.WorkerCount {
		delta := scaling.RecommendedWorkers - state.WorkerCount
		costImpact = fmt.Sprintf("Adding %d workers would increase compute costs by ~%d%%.", delta, delta*100/maxIntVal(state.WorkerCount, 1))
	} else if scaling.RecommendedWorkers < state.WorkerCount && state.WorkerCount > 2 {
		delta := state.WorkerCount - scaling.RecommendedWorkers
		costImpact = fmt.Sprintf("Removing %d workers could reduce compute costs by ~%d%%.", delta, delta*100/maxIntVal(state.WorkerCount, 1))
	}

	return &CapacityPlan{
		QueueID:          queueID,
		CurrentState:     state,
		Forecast:         forecast,
		Scaling:          scaling,
		SLOPredictions:   sloPredictions,
		UtilizationTrend: trend,
		CostImpact:       costImpact,
		GeneratedAt:      time.Now().UTC(),
	}, nil
}

func maxIntVal(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mean(data []float64) float64 {
	if len(data) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range data {
		sum += v
	}
	return sum / float64(len(data))
}

func computeStdDev(data []float64) float64 {
	if len(data) < 2 {
		return 0
	}
	avg := mean(data)
	sumSq := 0.0
	for _, v := range data {
		sumSq += (v - avg) * (v - avg)
	}
	return math.Sqrt(sumSq / float64(len(data)-1))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxFloat(data []float64) float64 {
	if len(data) == 0 {
		return 0
	}
	m := data[0]
	for _, v := range data[1:] {
		if v > m {
			m = v
		}
	}
	return m
}
