// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package forecast

import (
	"fmt"
	"math"
	"time"
)

// DrainTimeSLO represents an SLO target for queue drain time.
type DrainTimeSLO struct {
	QueueID       string        `json:"queue_id"`
	TargetDrain   time.Duration `json:"target_drain"`   // Target time to drain queue
	Window        time.Duration `json:"window"`          // Measurement window (e.g., 1h, 6h, 24h)
	CurrentDrain  time.Duration `json:"current_drain"`   // Current estimated drain time
	WorkerCount   int           `json:"worker_count"`
	Compliant     bool          `json:"compliant"`
}

// WorkerPlan provides required worker counts over time windows to meet SLOs.
type WorkerPlan struct {
	QueueID             string              `json:"queue_id"`
	CurrentWorkers      int                 `json:"current_workers"`
	Recommendations     []WindowPlan        `json:"recommendations"`
	TotalCostDelta      float64             `json:"total_cost_delta_pct"`
	GeneratedAt         time.Time           `json:"generated_at"`
}

// WindowPlan provides a scaling recommendation for a specific time window.
type WindowPlan struct {
	Window              string  `json:"window"`           // "1h", "6h", "24h"
	PredictedPeakDepth  float64 `json:"predicted_peak_depth"`
	RequiredWorkers     int     `json:"required_workers"`
	CurrentWorkers      int     `json:"current_workers"`
	Delta               int     `json:"delta"`
	CostImpactPct       float64 `json:"cost_impact_pct"`
	DrainTimeCompliant  bool    `json:"drain_time_compliant"`
}

// HPARecommendation generates a Kubernetes HPA-compatible scaling recommendation.
type HPARecommendation struct {
	QueueID              string  `json:"queue_id"`
	MinReplicas          int     `json:"min_replicas"`
	MaxReplicas          int     `json:"max_replicas"`
	TargetUtilization    int     `json:"target_utilization_pct"`
	ScaleUpStabilization int     `json:"scale_up_stabilization_seconds"`
	ScaleDownStabilization int   `json:"scale_down_stabilization_seconds"`
	CustomMetric         string  `json:"custom_metric"`
	CustomMetricTarget   float64 `json:"custom_metric_target"`
}

// PredictWorkerRequirements calculates required worker count to meet drain time SLO
// over multiple time windows.
func PredictWorkerRequirements(
	queueID string,
	depths []float64,
	timestamps []time.Time,
	currentWorkers int,
	throughputPerWorker float64,
	targetDrainTime time.Duration,
) (*WorkerPlan, error) {
	if len(depths) < 3 {
		return nil, fmt.Errorf("insufficient data for worker prediction")
	}
	if throughputPerWorker <= 0 {
		throughputPerWorker = 10.0
	}
	if targetDrainTime <= 0 {
		targetDrainTime = 5 * time.Minute
	}

	plan := &WorkerPlan{
		QueueID:        queueID,
		CurrentWorkers: currentWorkers,
		GeneratedAt:    time.Now().UTC(),
	}

	windows := []struct {
		label    string
		duration time.Duration
	}{
		{"1h", time.Hour},
		{"6h", 6 * time.Hour},
		{"24h", 24 * time.Hour},
	}

	for _, w := range windows {
		forecast, err := ForecastQueue(queueID, depths, timestamps, w.duration, 0)
		if err != nil {
			continue
		}

		peakDepth := depths[len(depths)-1]
		for _, pt := range forecast.Points {
			if pt.UpperBound > peakDepth {
				peakDepth = pt.UpperBound
			}
		}

		// Required workers = peakDepth / (throughputPerWorker * drainTimeMinutes)
		drainMinutes := targetDrainTime.Minutes()
		if drainMinutes <= 0 {
			drainMinutes = 5
		}
		required := int(math.Ceil(peakDepth / (throughputPerWorker * drainMinutes)))
		if required < 1 {
			required = 1
		}

		delta := required - currentWorkers
		costPct := 0.0
		if currentWorkers > 0 {
			costPct = float64(delta) / float64(currentWorkers) * 100
		}

		// Check if current setup meets drain time
		currentDrainTime := time.Duration(0)
		if currentWorkers > 0 && throughputPerWorker > 0 {
			currentDrainTime = time.Duration(peakDepth/(float64(currentWorkers)*throughputPerWorker)) * time.Minute
		}

		plan.Recommendations = append(plan.Recommendations, WindowPlan{
			Window:             w.label,
			PredictedPeakDepth: math.Round(peakDepth),
			RequiredWorkers:    required,
			CurrentWorkers:     currentWorkers,
			Delta:              delta,
			CostImpactPct:      math.Round(costPct*10) / 10,
			DrainTimeCompliant: currentDrainTime <= targetDrainTime,
		})
	}

	// Total cost delta is the max across windows
	maxCost := 0.0
	for _, r := range plan.Recommendations {
		if math.Abs(r.CostImpactPct) > math.Abs(maxCost) {
			maxCost = r.CostImpactPct
		}
	}
	plan.TotalCostDelta = maxCost

	return plan, nil
}

// GenerateHPARecommendation creates a Kubernetes HPA configuration recommendation.
func GenerateHPARecommendation(
	queueID string,
	depths []float64,
	currentWorkers int,
	throughputPerWorker float64,
	targetDrainTime time.Duration,
) HPARecommendation {
	if throughputPerWorker <= 0 {
		throughputPerWorker = 10.0
	}

	// Compute min/max replicas from historical depth
	minDepth := math.MaxFloat64
	maxDepth := 0.0
	for _, d := range depths {
		if d < minDepth {
			minDepth = d
		}
		if d > maxDepth {
			maxDepth = d
		}
	}

	drainMinutes := targetDrainTime.Minutes()
	if drainMinutes <= 0 {
		drainMinutes = 5
	}

	minReplicas := int(math.Max(1, math.Ceil(minDepth/(throughputPerWorker*drainMinutes))))
	maxReplicas := int(math.Max(float64(minReplicas*2), math.Ceil(maxDepth/(throughputPerWorker*drainMinutes)*1.5)))
	if maxReplicas < minReplicas+1 {
		maxReplicas = minReplicas + 2
	}

	// Target utilization: aim for 70% to leave headroom
	targetUtil := 70

	// Stabilization: scale up fast (60s), scale down slow (300s)
	scaleUpStab := 60
	scaleDownStab := 300

	return HPARecommendation{
		QueueID:                queueID,
		MinReplicas:            minReplicas,
		MaxReplicas:            maxReplicas,
		TargetUtilization:      targetUtil,
		ScaleUpStabilization:   scaleUpStab,
		ScaleDownStabilization: scaleDownStab,
		CustomMetric:           fmt.Sprintf("workergraph_queue_backlog_depth{queue_id=%q}", queueID),
		CustomMetricTarget:     math.Round(throughputPerWorker * drainMinutes),
	}
}

// ComputeDrainTimeSLO evaluates whether current worker capacity meets drain time SLO.
func ComputeDrainTimeSLO(queueID string, currentDepth float64, workerCount int, throughputPerWorker float64, target time.Duration) DrainTimeSLO {
	if throughputPerWorker <= 0 {
		throughputPerWorker = 10.0
	}

	currentDrain := time.Duration(0)
	if workerCount > 0 {
		drainMinutes := currentDepth / (float64(workerCount) * throughputPerWorker)
		currentDrain = time.Duration(drainMinutes * float64(time.Minute))
	}

	return DrainTimeSLO{
		QueueID:      queueID,
		TargetDrain:  target,
		CurrentDrain: currentDrain,
		WorkerCount:  workerCount,
		Compliant:    currentDrain <= target,
	}
}
