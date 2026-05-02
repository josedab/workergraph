// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"fmt"
	"math"
	"time"
)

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
