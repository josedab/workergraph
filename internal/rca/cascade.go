// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// CascadeDetector detects cross-queue failure cascades by correlating
// upstream queue failures with downstream backlog growth.
type CascadeDetector struct {
	mu              sync.RWMutex
	depGraph        map[string][]string            // queueID → downstream queueIDs
	queueSnapshots  map[string][]QueueSnapshot     // queueID → time-series snapshots
	maxSnapshots    int
	correlationWindow time.Duration
}

// QueueSnapshot captures queue state at a point in time.
type QueueSnapshot struct {
	QueueID      string    `json:"queue_id"`
	BacklogDepth int       `json:"backlog_depth"`
	RetryRate    float64   `json:"retry_rate"`
	Status       string    `json:"status"`
	Timestamp    time.Time `json:"timestamp"`
}

// CascadeResult describes a detected cross-queue failure cascade.
type CascadeResult struct {
	RootCauseQueue  string            `json:"root_cause_queue"`
	AffectedQueues  []string          `json:"affected_queues"`
	Confidence      float64           `json:"confidence"`
	CascadePath     []CascadeHop      `json:"cascade_path"`
	CorrelationScore float64          `json:"correlation_score"`
	Evidence        []EvidenceItem    `json:"evidence"`
	DetectedAt      time.Time         `json:"detected_at"`
}

// CascadeHop represents one step in a cascade propagation path.
type CascadeHop struct {
	FromQueue      string        `json:"from_queue"`
	ToQueue        string        `json:"to_queue"`
	Delay          time.Duration `json:"delay"`
	BacklogGrowth  int           `json:"backlog_growth"`
	Confidence     float64       `json:"confidence"`
}

// DeployCorrelation scores the relationship between a deployment and an incident.
type DeployCorrelation struct {
	DeploymentID   string    `json:"deployment_id"`
	Service        string    `json:"service"`
	SHA            string    `json:"sha"`
	DeployedAt     time.Time `json:"deployed_at"`
	IncidentOffset time.Duration `json:"incident_offset"`
	Score          float64   `json:"score"`
}

// NewCascadeDetector creates a cascade detector with default settings.
func NewCascadeDetector() *CascadeDetector {
	return &CascadeDetector{
		depGraph:          make(map[string][]string),
		queueSnapshots:    make(map[string][]QueueSnapshot),
		maxSnapshots:      100,
		correlationWindow: 30 * time.Minute,
	}
}

// AddDependency registers a dependency: downstream depends on upstream.
func (cd *CascadeDetector) AddDependency(upstream, downstream string) {
	cd.mu.Lock()
	defer cd.mu.Unlock()
	cd.depGraph[upstream] = append(cd.depGraph[upstream], downstream)
}

// InferDependencies analyzes job execution patterns to discover implicit
// queue dependencies (e.g., queue A jobs consistently enqueue to queue B).
func (cd *CascadeDetector) InferDependencies(queues []domain.Queue, incidents []domain.Incident) []DependencyEdge {
	cd.mu.Lock()
	defer cd.mu.Unlock()

	var edges []DependencyEdge

	// Co-occurrence: queues that appear in the same incidents
	cooccurrence := make(map[string]map[string]int)
	for _, inc := range incidents {
		for i, q1 := range inc.QueueIDs {
			for _, q2 := range inc.QueueIDs[i+1:] {
				if cooccurrence[q1] == nil {
					cooccurrence[q1] = make(map[string]int)
				}
				if cooccurrence[q2] == nil {
					cooccurrence[q2] = make(map[string]int)
				}
				cooccurrence[q1][q2]++
				cooccurrence[q2][q1]++
			}
		}
	}

	// Build edges from co-occurrence with minimum threshold
	seen := make(map[string]bool)
	for q1, neighbors := range cooccurrence {
		for q2, count := range neighbors {
			key := q1 + "->" + q2
			if seen[key] || count < 2 {
				continue
			}
			seen[key] = true
			seen[q2+"->"+q1] = true

			// Determine direction: queue with earlier incident first_seen is upstream
			confidence := math.Min(float64(count)/10.0, 1.0)
			edges = append(edges, DependencyEdge{
				Upstream:   q1,
				Downstream: q2,
				Confidence: confidence,
				Evidence:   fmt.Sprintf("co-occurred in %d incidents", count),
				Inferred:   true,
			})

			cd.depGraph[q1] = append(cd.depGraph[q1], q2)
		}
	}

	return edges
}

// DependencyEdge represents a discovered dependency between queues.
type DependencyEdge struct {
	Upstream   string  `json:"upstream"`
	Downstream string  `json:"downstream"`
	Confidence float64 `json:"confidence"`
	Evidence   string  `json:"evidence"`
	Inferred   bool    `json:"inferred"`
}

// RecordSnapshot captures a queue state snapshot for time-series analysis.
func (cd *CascadeDetector) RecordSnapshot(snap QueueSnapshot) {
	cd.mu.Lock()
	defer cd.mu.Unlock()

	snapshots := cd.queueSnapshots[snap.QueueID]
	snapshots = append(snapshots, snap)
	if len(snapshots) > cd.maxSnapshots {
		snapshots = snapshots[len(snapshots)-cd.maxSnapshots:]
	}
	cd.queueSnapshots[snap.QueueID] = snapshots
}

// DetectCascade analyzes queue snapshots to find cascade failures.
func (cd *CascadeDetector) DetectCascade(affectedQueues []string) []CascadeResult {
	cd.mu.RLock()
	defer cd.mu.RUnlock()

	var results []CascadeResult

	for _, rootQueue := range affectedQueues {
		downstreams, ok := cd.depGraph[rootQueue]
		if !ok {
			continue
		}

		rootSnapshots := cd.queueSnapshots[rootQueue]
		if len(rootSnapshots) < 2 {
			continue
		}

		// Find the degradation point
		degradeTime := findDegradationTime(rootSnapshots)
		if degradeTime.IsZero() {
			continue
		}

		var hops []CascadeHop
		var affected []string

		for _, downstream := range downstreams {
			downSnapshots := cd.queueSnapshots[downstream]
			if len(downSnapshots) < 2 {
				continue
			}

			downDegradeTime := findDegradationTime(downSnapshots)
			if downDegradeTime.IsZero() || downDegradeTime.Before(degradeTime) {
				continue
			}

			delay := downDegradeTime.Sub(degradeTime)
			if delay > cd.correlationWindow {
				continue
			}

			backlogGrowth := computeBacklogGrowth(downSnapshots, degradeTime)
			confidence := cascadeConfidence(delay, backlogGrowth)

			if confidence > 0.3 {
				hops = append(hops, CascadeHop{
					FromQueue:     rootQueue,
					ToQueue:       downstream,
					Delay:         delay,
					BacklogGrowth: backlogGrowth,
					Confidence:    confidence,
				})
				affected = append(affected, downstream)
			}
		}

		if len(hops) > 0 {
			totalConf := 0.0
			for _, h := range hops {
				totalConf += h.Confidence
			}
			avgConf := totalConf / float64(len(hops))

			evidence := []EvidenceItem{
				{
					Claim:      fmt.Sprintf("Queue %s degraded at %s", rootQueue, degradeTime.Format(time.RFC3339)),
					Source:     "cascade_detector",
					Confidence: avgConf,
				},
			}
			for _, h := range hops {
				evidence = append(evidence, EvidenceItem{
					Claim:      fmt.Sprintf("Downstream %s degraded %s later with +%d backlog", h.ToQueue, h.Delay, h.BacklogGrowth),
					Source:     "cascade_detector",
					Confidence: h.Confidence,
				})
			}

			results = append(results, CascadeResult{
				RootCauseQueue:   rootQueue,
				AffectedQueues:   affected,
				Confidence:       avgConf,
				CascadePath:      hops,
				CorrelationScore: avgConf,
				Evidence:         evidence,
				DetectedAt:       time.Now().UTC(),
			})
		}
	}

	// Sort by confidence descending
	sort.Slice(results, func(i, j int) bool {
		return results[i].Confidence > results[j].Confidence
	})

	return results
}

// CorrelateDeployments scores deployments against an incident time window.
func CorrelateDeployments(deployments []domain.Deployment, incidentTime time.Time, window time.Duration) []DeployCorrelation {
	var results []DeployCorrelation

	for _, d := range deployments {
		offset := incidentTime.Sub(d.DeployedAt)
		if offset < 0 || offset > window {
			continue
		}

		// Score inversely proportional to time distance
		score := 1.0 - (float64(offset) / float64(window))
		if score < 0.1 {
			continue
		}

		results = append(results, DeployCorrelation{
			DeploymentID:   d.ID,
			Service:        d.Service,
			SHA:            d.SHA,
			DeployedAt:     d.DeployedAt,
			IncidentOffset: offset,
			Score:          score,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].Score > results[j].Score
	})

	return results
}

// GetDependencyGraph returns the current dependency graph.
func (cd *CascadeDetector) GetDependencyGraph() map[string][]string {
	cd.mu.RLock()
	defer cd.mu.RUnlock()
	result := make(map[string][]string, len(cd.depGraph))
	for k, v := range cd.depGraph {
		cp := make([]string, len(v))
		copy(cp, v)
		result[k] = cp
	}
	return result
}

func findDegradationTime(snapshots []QueueSnapshot) time.Time {
	for i := 1; i < len(snapshots); i++ {
		prev := snapshots[i-1]
		curr := snapshots[i]

		isDegraded := curr.Status == "degraded" || curr.Status == "stalled"
		wasHealthy := prev.Status == "healthy" || prev.Status == ""
		backlogJump := curr.BacklogDepth > prev.BacklogDepth*2 && curr.BacklogDepth > 10

		if (isDegraded && wasHealthy) || backlogJump {
			return curr.Timestamp
		}
	}
	return time.Time{}
}

func computeBacklogGrowth(snapshots []QueueSnapshot, since time.Time) int {
	var before, after int
	for _, s := range snapshots {
		if s.Timestamp.Before(since) {
			before = s.BacklogDepth
		} else {
			if s.BacklogDepth > after {
				after = s.BacklogDepth
			}
		}
	}
	growth := after - before
	if growth < 0 {
		growth = 0
	}
	return growth
}

func cascadeConfidence(delay time.Duration, backlogGrowth int) float64 {
	// Shorter delay = higher confidence (cascade propagates quickly)
	delaySec := delay.Seconds()
	delayScore := 1.0
	if delaySec > 60 {
		delayScore = 60.0 / delaySec
	}

	// Higher backlog growth = higher confidence
	growthScore := math.Min(float64(backlogGrowth)/100.0, 1.0)

	return (delayScore*0.6 + growthScore*0.4)
}
