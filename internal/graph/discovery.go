// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graph

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// HealthStatus represents the health state of a node in the dependency map.
type HealthStatus string

const (
	HealthStatusHealthy  HealthStatus = "healthy"
	HealthStatusDegraded HealthStatus = "degraded"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusUnknown  HealthStatus = "unknown"
)

// DiscoveredDependency represents an inferred dependency between queues.
type DiscoveredDependency struct {
	FromQueueID   string    `json:"from_queue_id"`
	FromQueueName string    `json:"from_queue_name"`
	ToQueueID     string    `json:"to_queue_id"`
	ToQueueName   string    `json:"to_queue_name"`
	Confidence    float64   `json:"confidence"`
	Evidence      string    `json:"evidence"`
	DiscoveredAt  time.Time `json:"discovered_at"`
}

// HealthNode represents a node in the health map with propagated health.
type HealthNode struct {
	QueueID       string       `json:"queue_id"`
	QueueName     string       `json:"queue_name"`
	DirectHealth  HealthStatus `json:"direct_health"`
	PropagatedHealth HealthStatus `json:"propagated_health"`
	HealthScore   float64      `json:"health_score"`
	BlastRadius   int          `json:"blast_radius"`
	Upstream      []string     `json:"upstream"`
	Downstream    []string     `json:"downstream"`
}

// HealthMap represents the complete dependency health visualization.
type HealthMap struct {
	Nodes       []HealthNode           `json:"nodes"`
	Edges       []DiscoveredDependency `json:"edges"`
	ComputedAt  time.Time              `json:"computed_at"`
}

// DependencyDiscovery infers queue dependencies from correlation IDs and timing.
type DependencyDiscovery struct {
	mu           sync.RWMutex
	jobs         store.JobStore
	queues       store.QueueStore
	dependencies []DiscoveredDependency
}

// NewDependencyDiscovery creates a dependency discovery engine.
func NewDependencyDiscovery(jobs store.JobStore, queues store.QueueStore) *DependencyDiscovery {
	return &DependencyDiscovery{
		jobs:         jobs,
		queues:       queues,
		dependencies: make([]DiscoveredDependency, 0),
	}
}

// DiscoverFromCorrelationIDs analyzes jobs sharing correlation IDs to infer dependencies.
func (dd *DependencyDiscovery) DiscoverFromCorrelationIDs(ctx context.Context) ([]DiscoveredDependency, error) {
	if dd.jobs == nil {
		return nil, fmt.Errorf("discovery: job store is nil")
	}

	allJobs, err := dd.jobs.ListJobs(ctx, domain.JobFilters{})
	if err != nil {
		return nil, fmt.Errorf("discovery: list jobs: %w", err)
	}

	// Group jobs by correlation ID
	byCorrelation := make(map[string][]domain.Job)
	for _, job := range allJobs {
		if job.CorrelationID == "" {
			continue
		}
		byCorrelation[job.CorrelationID] = append(byCorrelation[job.CorrelationID], job)
	}

	// Build queue name map
	queues, err := dd.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("discovery: list queues: %w", err)
	}
	queueNames := make(map[string]string, len(queues))
	for _, q := range queues {
		queueNames[q.ID] = q.Name
	}

	// Infer dependencies from temporal ordering within correlation groups
	edgeCounts := make(map[string]int)
	now := time.Now().UTC()

	for _, jobs := range byCorrelation {
		if len(jobs) < 2 {
			continue
		}

		// Sort by creation time
		sort.Slice(jobs, func(i, j int) bool {
			return jobs[i].CreatedAt.Before(jobs[j].CreatedAt)
		})

		// Create edges between consecutive jobs in different queues
		for i := 0; i < len(jobs)-1; i++ {
			for j := i + 1; j < len(jobs); j++ {
				if jobs[i].QueueID == jobs[j].QueueID {
					continue
				}
				key := fmt.Sprintf("%s->%s", jobs[i].QueueID, jobs[j].QueueID)
				edgeCounts[key]++
				break // only connect to the next queue in sequence
			}
		}
	}

	dd.mu.Lock()
	defer dd.mu.Unlock()

	var discovered []DiscoveredDependency
	for key, count := range edgeCounts {
		var fromID, toID string
		fmt.Sscanf(key, "%s", &fromID)
		parts := splitEdgeKey(key)
		if len(parts) != 2 {
			continue
		}
		fromID, toID = parts[0], parts[1]

		confidence := math.Min(1.0, float64(count)/10.0)
		dep := DiscoveredDependency{
			FromQueueID:   fromID,
			FromQueueName: queueNames[fromID],
			ToQueueID:     toID,
			ToQueueName:   queueNames[toID],
			Confidence:    confidence,
			Evidence:      fmt.Sprintf("correlation_ids:%d", count),
			DiscoveredAt:  now,
		}
		discovered = append(discovered, dep)
		dd.dependencies = append(dd.dependencies, dep)
	}

	return discovered, nil
}

// GetDependencies returns all discovered dependencies.
func (dd *DependencyDiscovery) GetDependencies() []DiscoveredDependency {
	dd.mu.RLock()
	defer dd.mu.RUnlock()
	result := make([]DiscoveredDependency, len(dd.dependencies))
	copy(result, dd.dependencies)
	return result
}

// AddManualDependency adds a manually declared dependency.
func (dd *DependencyDiscovery) AddManualDependency(dep DiscoveredDependency) {
	dd.mu.Lock()
	defer dd.mu.Unlock()
	if dep.DiscoveredAt.IsZero() {
		dep.DiscoveredAt = time.Now().UTC()
	}
	if dep.Evidence == "" {
		dep.Evidence = "manual"
	}
	dd.dependencies = append(dd.dependencies, dep)
}

func splitEdgeKey(key string) []string {
	for i := range key {
		if i+2 < len(key) && key[i:i+2] == "->" {
			return []string{key[:i], key[i+2:]}
		}
	}
	return nil
}

// HealthPropagator computes propagated health across the dependency graph.
type HealthPropagator struct {
	queues store.QueueStore
}

// NewHealthPropagator creates a health propagation engine.
func NewHealthPropagator(queues store.QueueStore) *HealthPropagator {
	return &HealthPropagator{queues: queues}
}

// ComputeHealthMap builds the full health map with propagated health scores.
func (hp *HealthPropagator) ComputeHealthMap(ctx context.Context, deps []DiscoveredDependency) (*HealthMap, error) {
	queues, err := hp.queues.ListQueues(ctx, domain.QueueFilters{})
	if err != nil {
		return nil, fmt.Errorf("health: list queues: %w", err)
	}

	queueMap := make(map[string]domain.Queue, len(queues))
	for _, q := range queues {
		queueMap[q.ID] = q
	}

	// Build adjacency lists
	upstream := make(map[string][]string)
	downstream := make(map[string][]string)
	for _, dep := range deps {
		downstream[dep.FromQueueID] = append(downstream[dep.FromQueueID], dep.ToQueueID)
		upstream[dep.ToQueueID] = append(upstream[dep.ToQueueID], dep.FromQueueID)
	}

	// Compute direct health for each queue
	healthScores := make(map[string]float64, len(queues))
	for _, q := range queues {
		healthScores[q.ID] = computeDirectHealth(q)
	}

	// Forward propagation: unhealthy upstream degrades downstream
	propagated := make(map[string]float64, len(queues))
	for id, score := range healthScores {
		propagated[id] = score
	}
	for _, q := range queues {
		upstreamIDs := upstream[q.ID]
		if len(upstreamIDs) == 0 {
			continue
		}
		minUpstreamHealth := 1.0
		for _, uid := range upstreamIDs {
			if healthScores[uid] < minUpstreamHealth {
				minUpstreamHealth = healthScores[uid]
			}
		}
		// Propagated health is minimum of direct and upstream impact
		impactFactor := 0.7 // upstream issues have 70% impact
		upstreamImpact := 1.0 - (1.0-minUpstreamHealth)*impactFactor
		if upstreamImpact < propagated[q.ID] {
			propagated[q.ID] = upstreamImpact
		}
	}

	// Build health nodes
	nodes := make([]HealthNode, 0, len(queues))
	for _, q := range queues {
		blastRadius := computeBlastRadius(q.ID, downstream, make(map[string]bool))
		node := HealthNode{
			QueueID:          q.ID,
			QueueName:        q.Name,
			DirectHealth:     scoreToStatus(healthScores[q.ID]),
			PropagatedHealth: scoreToStatus(propagated[q.ID]),
			HealthScore:      propagated[q.ID],
			BlastRadius:      blastRadius,
			Upstream:         upstream[q.ID],
			Downstream:       downstream[q.ID],
		}
		nodes = append(nodes, node)
	}

	sort.Slice(nodes, func(i, j int) bool { return nodes[i].HealthScore < nodes[j].HealthScore })

	return &HealthMap{
		Nodes:      nodes,
		Edges:      deps,
		ComputedAt: time.Now().UTC(),
	}, nil
}

func computeDirectHealth(q domain.Queue) float64 {
	score := 1.0
	// Risk score impact
	score -= q.RiskScore * 0.4
	// Retry rate impact
	if q.RetryRate > 0.5 {
		score -= 0.3
	} else if q.RetryRate > 0.2 {
		score -= 0.15
	}
	// Status impact
	switch q.Status {
	case domain.QueueStatusStalled:
		score -= 0.4
	case domain.QueueStatusDegraded:
		score -= 0.2
	}
	if score < 0 {
		score = 0
	}
	return score
}

func scoreToStatus(score float64) HealthStatus {
	switch {
	case score >= 0.8:
		return HealthStatusHealthy
	case score >= 0.5:
		return HealthStatusDegraded
	case score > 0:
		return HealthStatusUnhealthy
	default:
		return HealthStatusUnknown
	}
}

func computeBlastRadius(id string, downstream map[string][]string, visited map[string]bool) int {
	if visited[id] {
		return 0
	}
	visited[id] = true
	count := 0
	for _, child := range downstream[id] {
		count += 1 + computeBlastRadius(child, downstream, visited)
	}
	return count
}
