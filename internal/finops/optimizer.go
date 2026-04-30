// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package finops provides cost analysis, attribution, and optimization recommendations for worker infrastructure.
package finops

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Recommendation represents a cost optimization recommendation.
type Recommendation struct {
	ID              string    `json:"id"`
	Type            string    `json:"type"` // "right_size", "consolidate", "spot_instance", "idle_cleanup"
	Priority        string    `json:"priority"` // "high", "medium", "low"
	QueueID         string    `json:"queue_id,omitempty"`
	QueueName       string    `json:"queue_name,omitempty"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	CurrentCost     float64   `json:"current_cost_per_hour"`
	ProjectedCost   float64   `json:"projected_cost_per_hour"`
	ProjectedSaving float64   `json:"projected_saving_per_hour"`
	AnnualSaving    float64   `json:"annual_saving"`
	Confidence      float64   `json:"confidence"`
	Status          string    `json:"status"` // "pending", "accepted", "rejected", "implemented"
	CreatedAt       time.Time `json:"created_at"`
	AcceptedAt      time.Time `json:"accepted_at,omitempty"`
	AcceptedBy      string    `json:"accepted_by,omitempty"`
}

// SavingsTracker tracks projected vs actual savings.
type SavingsTracker struct {
	mu              sync.RWMutex
	accepted        []Recommendation
	projectedTotal  float64
	actualTotal     float64
	trackingSince   time.Time
}

// SavingsSummary provides aggregate savings metrics.
type SavingsSummary struct {
	ProjectedAnnualSaving float64 `json:"projected_annual_saving"`
	ActualSaving          float64 `json:"actual_saving"`
	AcceptanceRate        float64 `json:"acceptance_rate"`
	TotalRecommendations  int     `json:"total_recommendations"`
	AcceptedCount         int     `json:"accepted_count"`
	RejectedCount         int     `json:"rejected_count"`
	PendingCount          int     `json:"pending_count"`
	ImplementedCount      int     `json:"implemented_count"`
	ROIMultiplier         float64 `json:"roi_multiplier"`
	TrackingSince         time.Time `json:"tracking_since"`
}

// CostOptimizer generates actionable cost reduction recommendations.
type CostOptimizer struct {
	mu              sync.RWMutex
	costEngine      *CostEngine
	queues          store.QueueStore
	workers         store.WorkerStore
	recommendations []Recommendation
	savings         *SavingsTracker
	recSeq          int

	// Thresholds for recommendations
	idleThreshold          float64       // worker utilization below this = idle
	consolidationThreshold int           // queues with fewer workers than this
	spotSavingsPercent     float64       // assumed savings from spot instances
	rightSizeBuffer        float64       // buffer above avg utilization for right-sizing
}

// OptimizerConfig configures the cost optimizer.
type OptimizerConfig struct {
	IdleThreshold          float64 `yaml:"idle_threshold" json:"idle_threshold"`
	ConsolidationThreshold int     `yaml:"consolidation_threshold" json:"consolidation_threshold"`
	SpotSavingsPercent     float64 `yaml:"spot_savings_percent" json:"spot_savings_percent"`
	RightSizeBuffer        float64 `yaml:"right_size_buffer" json:"right_size_buffer"`
}

// DefaultOptimizerConfig returns sensible defaults.
func DefaultOptimizerConfig() OptimizerConfig {
	return OptimizerConfig{
		IdleThreshold:          0.2,
		ConsolidationThreshold: 2,
		SpotSavingsPercent:     0.6,
		RightSizeBuffer:        0.3,
	}
}

// NewCostOptimizer creates a cost optimizer.
func NewCostOptimizer(costEngine *CostEngine, queues store.QueueStore, workers store.WorkerStore, cfg OptimizerConfig) *CostOptimizer {
	if cfg.IdleThreshold <= 0 {
		cfg.IdleThreshold = 0.2
	}
	if cfg.ConsolidationThreshold <= 0 {
		cfg.ConsolidationThreshold = 2
	}
	if cfg.SpotSavingsPercent <= 0 {
		cfg.SpotSavingsPercent = 0.6
	}
	if cfg.RightSizeBuffer <= 0 {
		cfg.RightSizeBuffer = 0.3
	}

	return &CostOptimizer{
		costEngine:             costEngine,
		queues:                 queues,
		workers:                workers,
		recommendations:        make([]Recommendation, 0),
		savings:                &SavingsTracker{trackingSince: time.Now().UTC()},
		idleThreshold:          cfg.IdleThreshold,
		consolidationThreshold: cfg.ConsolidationThreshold,
		spotSavingsPercent:     cfg.SpotSavingsPercent,
		rightSizeBuffer:        cfg.RightSizeBuffer,
	}
}

// Run starts the periodic optimization analysis loop.
func (co *CostOptimizer) Run(ctx context.Context) error {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := co.Analyze(ctx); err != nil {
				slog.Error("cost optimizer analysis failed", "error", err)
			}
		}
	}
}

// Analyze generates cost optimization recommendations.
func (co *CostOptimizer) Analyze(ctx context.Context) error {
	queues, err := co.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return fmt.Errorf("cost optimizer: list queues: %w", err)
	}

	workers, err := co.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return fmt.Errorf("cost optimizer: list workers: %w", err)
	}

	// Build worker utilization map
	workersByPool := make(map[string][]domain.Worker)
	for _, w := range workers {
		workersByPool[w.PoolID] = append(workersByPool[w.PoolID], w)
	}

	queueCosts := co.costEngine.ListQueueCosts()
	costByQueue := make(map[string]QueueCost)
	for _, qc := range queueCosts {
		costByQueue[qc.QueueID] = qc
	}

	now := time.Now().UTC()
	co.mu.Lock()
	defer co.mu.Unlock()

	// Clear stale pending recommendations
	var kept []Recommendation
	for _, r := range co.recommendations {
		if r.Status != "pending" || now.Sub(r.CreatedAt) < 24*time.Hour {
			kept = append(kept, r)
		}
	}
	co.recommendations = kept

	// Generate new recommendations
	for _, q := range queues {
		poolWorkers := workersByPool[q.ID]
		queueCost := costByQueue[q.ID]

		// 1. Right-sizing: detect over-provisioned worker pools
		co.analyzeRightSizing(q, poolWorkers, queueCost, now)

		// 2. Consolidation: detect underutilized queues
		co.analyzeConsolidation(q, poolWorkers, queueCost, now)

		// 3. Spot/preemptible instance opportunities
		co.analyzeSpotOpportunities(q, poolWorkers, queueCost, now)

		// 4. Idle cleanup: workers doing nothing
		co.analyzeIdleWorkers(q, poolWorkers, queueCost, now)
	}

	return nil
}

func (co *CostOptimizer) analyzeRightSizing(q domain.Queue, workers []domain.Worker, cost QueueCost, now time.Time) {
	if len(workers) < 2 {
		return
	}

	avgOccupancy := 0.0
	for _, w := range workers {
		avgOccupancy += w.Occupancy
	}
	avgOccupancy /= float64(len(workers))

	// If average utilization is low, recommend right-sizing
	if avgOccupancy < 0.5 && len(workers) > 1 {
		optimalCount := int(float64(len(workers)) * (avgOccupancy + co.rightSizeBuffer))
		if optimalCount < 1 {
			optimalCount = 1
		}
		if optimalCount >= len(workers) {
			return
		}

		currentCost := cost.CostPerHour
		projectedCost := currentCost * float64(optimalCount) / float64(len(workers))
		saving := currentCost - projectedCost

		co.addRecommendation(Recommendation{
			Type:            "right_size",
			Priority:        priorityFromSaving(saving),
			QueueID:         q.ID,
			QueueName:       q.Name,
			Title:           fmt.Sprintf("Right-size %s: reduce from %d to %d workers", queueName(q), len(workers), optimalCount),
			Description:     fmt.Sprintf("Average worker utilization is %.0f%%. Reducing to %d workers maintains %.0f%% headroom.", avgOccupancy*100, optimalCount, co.rightSizeBuffer*100),
			CurrentCost:     currentCost,
			ProjectedCost:   projectedCost,
			ProjectedSaving: saving,
			AnnualSaving:    saving * 24 * 365,
			Confidence:      0.8,
			Status:          "pending",
			CreatedAt:       now,
		})
	}
}

func (co *CostOptimizer) analyzeConsolidation(q domain.Queue, workers []domain.Worker, cost QueueCost, now time.Time) {
	if len(workers) > co.consolidationThreshold {
		return
	}
	if q.BacklogDepth > 10 {
		return
	}

	// Low worker count + low backlog = candidate for consolidation
	if len(workers) <= co.consolidationThreshold && q.BacklogDepth <= 5 {
		saving := cost.CostPerHour * 0.5

		co.addRecommendation(Recommendation{
			Type:            "consolidate",
			Priority:        "low",
			QueueID:         q.ID,
			QueueName:       q.Name,
			Title:           fmt.Sprintf("Consolidate underutilized queue %s", queueName(q)),
			Description:     fmt.Sprintf("Queue has only %d workers and backlog of %d. Consider merging with a similar queue.", len(workers), q.BacklogDepth),
			CurrentCost:     cost.CostPerHour,
			ProjectedCost:   cost.CostPerHour * 0.5,
			ProjectedSaving: saving,
			AnnualSaving:    saving * 24 * 365,
			Confidence:      0.5,
			Status:          "pending",
			CreatedAt:       now,
		})
	}
}

func (co *CostOptimizer) analyzeSpotOpportunities(q domain.Queue, workers []domain.Worker, cost QueueCost, now time.Time) {
	if len(workers) == 0 || cost.CostPerHour == 0 {
		return
	}

	// Queues with low retry rates and tolerant workloads are spot candidates
	if q.RetryRate < 0.1 && q.RiskScore < 30 {
		saving := cost.CostPerHour * co.spotSavingsPercent

		co.addRecommendation(Recommendation{
			Type:            "spot_instance",
			Priority:        priorityFromSaving(saving),
			QueueID:         q.ID,
			QueueName:       q.Name,
			Title:           fmt.Sprintf("Use spot instances for %s workers", queueName(q)),
			Description:     fmt.Sprintf("Queue has low retry rate (%.1f%%) and low risk score (%.0f), making it suitable for spot/preemptible instances with ~%.0f%% savings.", q.RetryRate*100, q.RiskScore, co.spotSavingsPercent*100),
			CurrentCost:     cost.CostPerHour,
			ProjectedCost:   cost.CostPerHour * (1 - co.spotSavingsPercent),
			ProjectedSaving: saving,
			AnnualSaving:    saving * 24 * 365,
			Confidence:      0.65,
			Status:          "pending",
			CreatedAt:       now,
		})
	}
}

func (co *CostOptimizer) analyzeIdleWorkers(q domain.Queue, workers []domain.Worker, cost QueueCost, now time.Time) {
	idleCount := 0
	for _, w := range workers {
		if w.Status == domain.WorkerStatusIdle && w.Occupancy < co.idleThreshold {
			idleCount++
		}
	}

	if idleCount == 0 || len(workers) == 0 {
		return
	}

	idleRatio := float64(idleCount) / float64(len(workers))
	if idleRatio > 0.5 {
		saving := cost.CostPerHour * idleRatio * 0.8

		co.addRecommendation(Recommendation{
			Type:            "idle_cleanup",
			Priority:        priorityFromSaving(saving),
			QueueID:         q.ID,
			QueueName:       q.Name,
			Title:           fmt.Sprintf("Remove %d idle workers from %s", idleCount, queueName(q)),
			Description:     fmt.Sprintf("%d of %d workers (%.0f%%) are idle with <%.0f%% utilization. Consider scaling down or auto-scaling.", idleCount, len(workers), idleRatio*100, co.idleThreshold*100),
			CurrentCost:     cost.CostPerHour,
			ProjectedCost:   cost.CostPerHour * (1 - idleRatio*0.8),
			ProjectedSaving: saving,
			AnnualSaving:    saving * 24 * 365,
			Confidence:      0.85,
			Status:          "pending",
			CreatedAt:       now,
		})
	}
}

func (co *CostOptimizer) addRecommendation(rec Recommendation) {
	// Deduplicate by queue + type
	for _, existing := range co.recommendations {
		if existing.QueueID == rec.QueueID && existing.Type == rec.Type && existing.Status == "pending" {
			return
		}
	}
	co.recSeq++
	rec.ID = fmt.Sprintf("rec_%d_%d", time.Now().Unix(), co.recSeq)
	co.recommendations = append(co.recommendations, rec)
}

// ListRecommendations returns all recommendations, sorted by annual saving.
func (co *CostOptimizer) ListRecommendations() []Recommendation {
	co.mu.RLock()
	defer co.mu.RUnlock()

	result := make([]Recommendation, len(co.recommendations))
	copy(result, co.recommendations)
	sort.Slice(result, func(i, j int) bool {
		return result[i].AnnualSaving > result[j].AnnualSaving
	})
	return result
}

// AcceptRecommendation marks a recommendation as accepted.
func (co *CostOptimizer) AcceptRecommendation(recID, acceptedBy string) error {
	co.mu.Lock()
	defer co.mu.Unlock()

	for i := range co.recommendations {
		if co.recommendations[i].ID == recID {
			co.recommendations[i].Status = "accepted"
			co.recommendations[i].AcceptedAt = time.Now().UTC()
			co.recommendations[i].AcceptedBy = acceptedBy

			co.savings.mu.Lock()
			co.savings.projectedTotal += co.recommendations[i].AnnualSaving
			co.savings.accepted = append(co.savings.accepted, co.recommendations[i])
			co.savings.mu.Unlock()

			return nil
		}
	}
	return fmt.Errorf("recommendation %s not found", recID)
}

// RejectRecommendation marks a recommendation as rejected.
func (co *CostOptimizer) RejectRecommendation(recID string) error {
	co.mu.Lock()
	defer co.mu.Unlock()

	for i := range co.recommendations {
		if co.recommendations[i].ID == recID {
			co.recommendations[i].Status = "rejected"
			return nil
		}
	}
	return fmt.Errorf("recommendation %s not found", recID)
}

// GetSavingsSummary returns aggregate savings metrics.
func (co *CostOptimizer) GetSavingsSummary() SavingsSummary {
	co.mu.RLock()
	defer co.mu.RUnlock()

	summary := SavingsSummary{
		TotalRecommendations: len(co.recommendations),
		TrackingSince:        co.savings.trackingSince,
	}

	for _, r := range co.recommendations {
		switch r.Status {
		case "pending":
			summary.PendingCount++
		case "accepted":
			summary.AcceptedCount++
			summary.ProjectedAnnualSaving += r.AnnualSaving
		case "rejected":
			summary.RejectedCount++
		case "implemented":
			summary.ImplementedCount++
			summary.ActualSaving += r.AnnualSaving
		}
	}

	decided := summary.AcceptedCount + summary.RejectedCount
	if decided > 0 {
		summary.AcceptanceRate = float64(summary.AcceptedCount) / float64(decided) * 100
	}

	if summary.ProjectedAnnualSaving > 0 {
		summary.ROIMultiplier = summary.ActualSaving / summary.ProjectedAnnualSaving
	}

	return summary
}

func priorityFromSaving(savingPerHour float64) string {
	annualized := savingPerHour * 24 * 365
	switch {
	case annualized > 10000:
		return "high"
	case annualized > 1000:
		return "medium"
	default:
		return "low"
	}
}

func queueName(q domain.Queue) string {
	if q.Name != "" {
		return q.Name
	}
	return q.ID
}
