// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package finops

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// ComputeType represents a cloud compute pricing model.
type ComputeType string

const (
	ComputeTypeEC2     ComputeType = "ec2"
	ComputeTypeFargate ComputeType = "fargate"
	ComputeTypeGKE     ComputeType = "gke"
	ComputeTypeCustom  ComputeType = "custom"
)

// PricingEntry defines the cost per hour for a compute instance type.
type PricingEntry struct {
	ComputeType  ComputeType `json:"compute_type" yaml:"compute_type"`
	InstanceType string      `json:"instance_type" yaml:"instance_type"`
	CostPerHour  float64     `json:"cost_per_hour" yaml:"cost_per_hour"`
	VCPU         int         `json:"vcpu" yaml:"vcpu"`
	MemoryGB     float64     `json:"memory_gb" yaml:"memory_gb"`
}

// QueueCost represents computed cost attribution for a queue.
type QueueCost struct {
	QueueID           string    `json:"queue_id"`
	QueueName         string    `json:"queue_name"`
	CostPerHour       float64   `json:"cost_per_hour"`
	CostPerDay        float64   `json:"cost_per_day"`
	CostPerJob        float64   `json:"cost_per_job"`
	WorkerCount       int       `json:"worker_count"`
	ComputeType       string    `json:"compute_type"`
	MeasuredAt        time.Time `json:"measured_at"`
}

// OwnerCost represents aggregated costs for an owner/team.
type OwnerCost struct {
	OwnerID     string    `json:"owner_id"`
	TeamName    string    `json:"team_name"`
	TotalCost   float64   `json:"total_cost_per_hour"`
	QueueCount  int       `json:"queue_count"`
	MeasuredAt  time.Time `json:"measured_at"`
}

// CostAnomaly represents a detected cost spike.
type CostAnomaly struct {
	QueueID      string    `json:"queue_id"`
	CurrentCost  float64   `json:"current_cost"`
	BaselineCost float64   `json:"baseline_cost"`
	Ratio        float64   `json:"ratio"`
	Severity     string    `json:"severity"`
	DetectedAt   time.Time `json:"detected_at"`
}

// PricingTable holds the cost model for compute instances.
type PricingTable struct {
	mu      sync.RWMutex
	entries map[string]PricingEntry
}

// NewPricingTable creates a pricing table with default entries.
func NewPricingTable() *PricingTable {
	pt := &PricingTable{entries: make(map[string]PricingEntry)}
	// Default pricing for common instance types
	defaults := []PricingEntry{
		{ComputeType: ComputeTypeEC2, InstanceType: "t3.medium", CostPerHour: 0.0416, VCPU: 2, MemoryGB: 4},
		{ComputeType: ComputeTypeEC2, InstanceType: "t3.large", CostPerHour: 0.0832, VCPU: 2, MemoryGB: 8},
		{ComputeType: ComputeTypeEC2, InstanceType: "m5.large", CostPerHour: 0.096, VCPU: 2, MemoryGB: 8},
		{ComputeType: ComputeTypeEC2, InstanceType: "m5.xlarge", CostPerHour: 0.192, VCPU: 4, MemoryGB: 16},
		{ComputeType: ComputeTypeFargate, InstanceType: "0.25vcpu-0.5gb", CostPerHour: 0.01262, VCPU: 1, MemoryGB: 0.5},
		{ComputeType: ComputeTypeFargate, InstanceType: "0.5vcpu-1gb", CostPerHour: 0.02524, VCPU: 1, MemoryGB: 1},
		{ComputeType: ComputeTypeFargate, InstanceType: "1vcpu-2gb", CostPerHour: 0.05048, VCPU: 1, MemoryGB: 2},
		{ComputeType: ComputeTypeGKE, InstanceType: "e2-medium", CostPerHour: 0.03351, VCPU: 2, MemoryGB: 4},
		{ComputeType: ComputeTypeGKE, InstanceType: "e2-standard-4", CostPerHour: 0.13405, VCPU: 4, MemoryGB: 16},
		{ComputeType: ComputeTypeCustom, InstanceType: "default", CostPerHour: 0.05, VCPU: 1, MemoryGB: 2},
	}
	for _, e := range defaults {
		pt.entries[string(e.ComputeType)+":"+e.InstanceType] = e
	}
	return pt
}

// SetEntry adds or updates a pricing entry.
func (pt *PricingTable) SetEntry(entry PricingEntry) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.entries[string(entry.ComputeType)+":"+entry.InstanceType] = entry
}

// GetEntry returns the pricing entry for a compute type and instance type.
func (pt *PricingTable) GetEntry(computeType, instanceType string) (PricingEntry, bool) {
	pt.mu.RLock()
	defer pt.mu.RUnlock()
	e, ok := pt.entries[computeType+":"+instanceType]
	return e, ok
}

// DefaultCostPerHour returns a reasonable default cost when no specific entry matches.
func (pt *PricingTable) DefaultCostPerHour() float64 {
	return 0.05
}

// CostEngine computes cost attribution for queues and owners.
type CostEngine struct {
	mu           sync.RWMutex
	pricing      *PricingTable
	queues       store.QueueStore
	workers      store.WorkerStore
	owners       store.OwnerStore
	queueCosts   map[string]QueueCost
	ownerCosts   map[string]OwnerCost
	anomalies    []CostAnomaly
	baselines    map[string]float64
	spikeRatio   float64
}

// NewCostEngine creates a cost engine with the given pricing table.
func NewCostEngine(pricing *PricingTable, queues store.QueueStore, workers store.WorkerStore, owners store.OwnerStore) *CostEngine {
	if pricing == nil {
		pricing = NewPricingTable()
	}
	return &CostEngine{
		pricing:    pricing,
		queues:     queues,
		workers:    workers,
		owners:     owners,
		queueCosts: make(map[string]QueueCost),
		ownerCosts: make(map[string]OwnerCost),
		baselines:  make(map[string]float64),
		spikeRatio: 2.0,
	}
}

// Run starts periodic cost computation. It blocks until the context is cancelled.
func (ce *CostEngine) Run(ctx context.Context) error {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := ce.ComputeAll(ctx); err != nil {
				slog.Error("finops computation failed", "error", err)
			}
		}
	}
}

// ComputeAll computes costs for all queues and owners.
func (ce *CostEngine) ComputeAll(ctx context.Context) error {
	queues, err := ce.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return fmt.Errorf("finops: list queues: %w", err)
	}

	workers, err := ce.workers.ListWorkers(ctx, domain.WorkerFilters{})
	if err != nil {
		return fmt.Errorf("finops: list workers: %w", err)
	}

	// Count workers per pool
	workersByPool := make(map[string]int)
	for _, w := range workers {
		if w.Status != domain.WorkerStatusOffline {
			workersByPool[w.PoolID]++
		}
	}

	now := time.Now().UTC()
	ce.mu.Lock()
	defer ce.mu.Unlock()

	var newAnomalies []CostAnomaly
	ownerAgg := make(map[string]*OwnerCost)

	for _, q := range queues {
		workerCount := workersByPool[q.ID]
		if workerCount == 0 {
			workerCount = 1
		}

		costPerHour := ce.pricing.DefaultCostPerHour() * float64(workerCount)

		qc := QueueCost{
			QueueID:     q.ID,
			QueueName:   q.Name,
			CostPerHour: costPerHour,
			CostPerDay:  costPerHour * 24,
			WorkerCount: workerCount,
			ComputeType: "default",
			MeasuredAt:  now,
		}
		if q.BacklogDepth > 0 {
			qc.CostPerJob = costPerHour / math.Max(float64(q.BacklogDepth), 1.0)
		}

		ce.queueCosts[q.ID] = qc

		// Anomaly detection: check if cost exceeds baseline by spike ratio
		if baseline, ok := ce.baselines[q.ID]; ok && baseline > 0 {
			ratio := costPerHour / baseline
			if ratio >= ce.spikeRatio {
				severity := "warning"
				if ratio >= 3.0 {
					severity = "critical"
				}
				newAnomalies = append(newAnomalies, CostAnomaly{
					QueueID:      q.ID,
					CurrentCost:  costPerHour,
					BaselineCost: baseline,
					Ratio:        ratio,
					Severity:     severity,
					DetectedAt:   now,
				})
			}
		}
		// Update baseline (simple EMA)
		if prev, ok := ce.baselines[q.ID]; ok {
			ce.baselines[q.ID] = prev*0.9 + costPerHour*0.1
		} else {
			ce.baselines[q.ID] = costPerHour
		}

		// Aggregate by owner
		if q.OwnerID != "" {
			if _, ok := ownerAgg[q.OwnerID]; !ok {
				ownerAgg[q.OwnerID] = &OwnerCost{OwnerID: q.OwnerID, MeasuredAt: now}
			}
			ownerAgg[q.OwnerID].TotalCost += costPerHour
			ownerAgg[q.OwnerID].QueueCount++
		}
	}

	ce.anomalies = newAnomalies
	for id, oc := range ownerAgg {
		ce.ownerCosts[id] = *oc
	}

	return nil
}

// ListQueueCosts returns computed costs for all queues.
func (ce *CostEngine) ListQueueCosts() []QueueCost {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	result := make([]QueueCost, 0, len(ce.queueCosts))
	for _, qc := range ce.queueCosts {
		result = append(result, qc)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CostPerHour > result[j].CostPerHour })
	return result
}

// ListOwnerCosts returns aggregated costs per owner.
func (ce *CostEngine) ListOwnerCosts() []OwnerCost {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	result := make([]OwnerCost, 0, len(ce.ownerCosts))
	for _, oc := range ce.ownerCosts {
		result = append(result, oc)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].TotalCost > result[j].TotalCost })
	return result
}

// ListAnomalies returns detected cost anomalies.
func (ce *CostEngine) ListAnomalies() []CostAnomaly {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	result := make([]CostAnomaly, len(ce.anomalies))
	copy(result, ce.anomalies)
	return result
}
