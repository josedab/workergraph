// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// MetricSample represents a single time-series data point for ML anomaly detection.
type MetricSample struct {
	Timestamp    time.Time
	QueueID      string
	BacklogDepth float64
	RetryRate    float64
	Latency      float64
	RiskScore    float64
}

// MetricBuffer stores rolling time-series metrics for ML detectors.
type MetricBuffer struct {
	mu      sync.RWMutex
	samples map[string][]MetricSample // queueID -> samples
	maxSize int
	maxAge  time.Duration
}

// NewMetricBuffer creates a metric buffer with the given capacity and retention.
func NewMetricBuffer(maxSize int, maxAge time.Duration) *MetricBuffer {
	if maxSize <= 0 {
		maxSize = 1000
	}
	if maxAge <= 0 {
		maxAge = 24 * time.Hour
	}
	return &MetricBuffer{
		samples: make(map[string][]MetricSample),
		maxSize: maxSize,
		maxAge:  maxAge,
	}
}

// Add records a metric sample and evicts old entries.
func (mb *MetricBuffer) Add(sample MetricSample) {
	mb.mu.Lock()
	defer mb.mu.Unlock()

	samples := mb.samples[sample.QueueID]
	samples = append(samples, sample)

	cutoff := time.Now().Add(-mb.maxAge)
	start := 0
	for start < len(samples) && samples[start].Timestamp.Before(cutoff) {
		start++
	}
	samples = samples[start:]

	if len(samples) > mb.maxSize {
		samples = samples[len(samples)-mb.maxSize:]
	}

	mb.samples[sample.QueueID] = samples
}

// GetSamples returns samples for a queue within the given time range.
func (mb *MetricBuffer) GetSamples(queueID string, since time.Time) []MetricSample {
	mb.mu.RLock()
	defer mb.mu.RUnlock()

	samples := mb.samples[queueID]
	var result []MetricSample
	for _, s := range samples {
		if !s.Timestamp.Before(since) {
			result = append(result, s)
		}
	}
	return result
}

// AllQueueIDs returns all queue IDs with buffered metrics.
func (mb *MetricBuffer) AllQueueIDs() []string {
	mb.mu.RLock()
	defer mb.mu.RUnlock()

	ids := make([]string, 0, len(mb.samples))
	for id := range mb.samples {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// IsolationForestDetector uses an isolation forest algorithm to detect
// anomalous queue behavior based on multi-dimensional metric vectors.
type IsolationForestDetector struct {
	buffer      *MetricBuffer
	numTrees    int
	sampleSize  int
	threshold   float64
	minSamples  int
}

// NewIsolationForestDetector creates an isolation forest anomaly detector.
// threshold controls sensitivity (lower = more anomalies detected, typical: 0.5-0.7).
func NewIsolationForestDetector(buffer *MetricBuffer, threshold float64) *IsolationForestDetector {
	if threshold <= 0 || threshold > 1 {
		threshold = 0.6
	}
	return &IsolationForestDetector{
		buffer:     buffer,
		numTrees:   100,
		sampleSize: 256,
		threshold:  threshold,
		minSamples: 30,
	}
}

func (d *IsolationForestDetector) Name() string { return "isolation_forest" }

func (d *IsolationForestDetector) Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	var incidents []domain.Incident
	now := time.Now().UTC()

	// Ingest current snapshot into buffer
	for _, q := range snapshot.Queues {
		d.buffer.Add(MetricSample{
			Timestamp:    now,
			QueueID:      q.ID,
			BacklogDepth: float64(q.BacklogDepth),
			RetryRate:    q.RetryRate,
			Latency:      float64(q.DrainETASeconds),
			RiskScore:    q.RiskScore,
		})
	}

	for _, q := range snapshot.Queues {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		samples := d.buffer.GetSamples(q.ID, now.Add(-24*time.Hour))
		if len(samples) < d.minSamples {
			continue
		}

		// Build feature vectors: [backlog, retry_rate, latency, risk_score]
		vectors := make([][]float64, len(samples))
		for i, s := range samples {
			vectors[i] = []float64{s.BacklogDepth, s.RetryRate, s.Latency, s.RiskScore}
		}

		// Compute anomaly score for the latest sample
		latest := vectors[len(vectors)-1]
		score := isolationForestScore(vectors, latest, d.numTrees, d.sampleSize)

		if score > d.threshold {
			severity := anomalyScoreToSeverity(score)
			incidents = append(incidents, newIncident(
				IncidentTypeMLAnomaly,
				q.WorkspaceID,
				[]string{q.ID},
				severity,
				[]domain.Finding{{
					Summary:    fmt.Sprintf("ML anomaly detected on %s (isolation forest score=%.2f)", queueLabel(q), score),
					Confidence: score,
					EvidenceRefs: []string{
						fmt.Sprintf("backlog=%d", q.BacklogDepth),
						fmt.Sprintf("retry_rate=%.3f", q.RetryRate),
						fmt.Sprintf("risk_score=%.1f", q.RiskScore),
					},
				}},
				now,
			))
		}
	}
	return incidents, nil
}

// IncidentTypeMLAnomaly is the incident type for ML-detected anomalies.
const IncidentTypeMLAnomaly domain.IncidentType = "ml_anomaly"

// isolationForestScore computes the anomaly score for a point using isolation forest.
// Returns value between 0 (normal) and 1 (anomalous).
func isolationForestScore(data [][]float64, point []float64, numTrees, sampleSize int) float64 {
	if len(data) == 0 {
		return 0
	}
	if sampleSize > len(data) {
		sampleSize = len(data)
	}

	totalDepth := 0.0
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	for t := 0; t < numTrees; t++ {
		// Subsample
		indices := rng.Perm(len(data))[:sampleSize]
		subset := make([][]float64, sampleSize)
		for i, idx := range indices {
			subset[i] = data[idx]
		}
		depth := isolatePoint(subset, point, 0, maxTreeDepth(sampleSize), rng)
		totalDepth += float64(depth)
	}

	avgDepth := totalDepth / float64(numTrees)
	// Anomaly score: s(x,n) = 2^(-E(h(x)) / c(n))
	cn := averagePathLength(float64(sampleSize))
	if cn <= 0 {
		return 0
	}
	return math.Pow(2, -avgDepth/cn)
}

func isolatePoint(data [][]float64, point []float64, depth, maxDepth int, rng *rand.Rand) int {
	if depth >= maxDepth || len(data) <= 1 {
		return depth
	}

	dims := len(point)
	if dims == 0 {
		return depth
	}

	// Pick random dimension and split value
	dim := rng.Intn(dims)
	minVal, maxVal := data[0][dim], data[0][dim]
	for _, d := range data {
		if d[dim] < minVal {
			minVal = d[dim]
		}
		if d[dim] > maxVal {
			maxVal = d[dim]
		}
	}

	if minVal == maxVal {
		return depth
	}

	split := minVal + rng.Float64()*(maxVal-minVal)

	var left, right [][]float64
	for _, d := range data {
		if d[dim] < split {
			left = append(left, d)
		} else {
			right = append(right, d)
		}
	}

	if point[dim] < split {
		return isolatePoint(left, point, depth+1, maxDepth, rng)
	}
	return isolatePoint(right, point, depth+1, maxDepth, rng)
}

func maxTreeDepth(n int) int {
	if n <= 1 {
		return 0
	}
	return int(math.Ceil(math.Log2(float64(n))))
}

// averagePathLength returns the average path length of unsuccessful search in BST.
func averagePathLength(n float64) float64 {
	if n <= 1 {
		return 0
	}
	if n <= 2 {
		return 1
	}
	return 2*(math.Log(n-1)+0.5772156649) - 2*(n-1)/n
}

// DBSCANDetector clusters queue metrics to identify outlier queues
// that don't belong to any normal behavior cluster.
type DBSCANDetector struct {
	buffer     *MetricBuffer
	epsilon    float64
	minPoints  int
	minSamples int
}

// NewDBSCANDetector creates a DBSCAN-based anomaly detector.
// epsilon controls the neighborhood radius; minPoints is the minimum cluster size.
func NewDBSCANDetector(buffer *MetricBuffer, epsilon float64, minPoints int) *DBSCANDetector {
	if epsilon <= 0 {
		epsilon = 2.0
	}
	if minPoints <= 0 {
		minPoints = 3
	}
	return &DBSCANDetector{
		buffer:     buffer,
		epsilon:    epsilon,
		minPoints:  minPoints,
		minSamples: 10,
	}
}

func (d *DBSCANDetector) Name() string { return "dbscan_clustering" }

func (d *DBSCANDetector) Detect(ctx context.Context, snapshot *Snapshot) ([]domain.Incident, error) {
	if len(snapshot.Queues) < d.minPoints {
		return nil, nil
	}

	// Build feature vectors from current snapshot (cross-queue clustering)
	vectors := make([]queueVector, 0, len(snapshot.Queues))
	for _, q := range snapshot.Queues {
		vectors = append(vectors, queueVector{
			queue:  q,
			vector: []float64{float64(q.BacklogDepth), q.RetryRate * 100, float64(q.DrainETASeconds), q.RiskScore},
		})
	}

	// Normalize features
	normalized := normalizeVectors(vectors)

	// Run DBSCAN
	labels := dbscan(normalized, d.epsilon, d.minPoints)

	var incidents []domain.Incident
	now := time.Now().UTC()
	for i, label := range labels {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		if label == -1 { // Noise point = anomaly
			q := vectors[i].queue
			incidents = append(incidents, newIncident(
				IncidentTypeMLAnomaly,
				q.WorkspaceID,
				[]string{q.ID},
				domain.IncidentSeveritySEV3,
				[]domain.Finding{{
					Summary:    fmt.Sprintf("DBSCAN outlier: %s has unusual metric profile compared to peer queues", queueLabel(q)),
					Confidence: 0.65,
					EvidenceRefs: []string{
						fmt.Sprintf("backlog=%d", q.BacklogDepth),
						fmt.Sprintf("retry_rate=%.3f", q.RetryRate),
						fmt.Sprintf("cluster=noise"),
					},
				}},
				now,
			))
		}
	}
	return incidents, nil
}

func normalizeVectors(vectors []queueVector) [][]float64 {
	if len(vectors) == 0 {
		return nil
	}
	dims := len(vectors[0].vector)
	mins := make([]float64, dims)
	maxs := make([]float64, dims)
	for d := 0; d < dims; d++ {
		mins[d] = vectors[0].vector[d]
		maxs[d] = vectors[0].vector[d]
	}
	for _, v := range vectors {
		for d := 0; d < dims; d++ {
			if v.vector[d] < mins[d] {
				mins[d] = v.vector[d]
			}
			if v.vector[d] > maxs[d] {
				maxs[d] = v.vector[d]
			}
		}
	}

	result := make([][]float64, len(vectors))
	for i, v := range vectors {
		normalized := make([]float64, dims)
		for d := 0; d < dims; d++ {
			rng := maxs[d] - mins[d]
			if rng > 0 {
				normalized[d] = (v.vector[d] - mins[d]) / rng
			}
		}
		result[i] = normalized
	}
	return result
}

// dbscan implements the DBSCAN clustering algorithm.
// Returns cluster labels (-1 = noise, 0+ = cluster ID).
func dbscan(points [][]float64, eps float64, minPts int) []int {
	n := len(points)
	labels := make([]int, n)
	for i := range labels {
		labels[i] = -2 // unvisited
	}

	clusterID := 0
	for i := 0; i < n; i++ {
		if labels[i] != -2 {
			continue
		}
		neighbors := regionQuery(points, i, eps)
		if len(neighbors) < minPts {
			labels[i] = -1 // noise
			continue
		}

		labels[i] = clusterID
		seeds := make([]int, len(neighbors))
		copy(seeds, neighbors)

		for j := 0; j < len(seeds); j++ {
			q := seeds[j]
			if q == i {
				continue
			}
			if labels[q] == -1 {
				labels[q] = clusterID
			}
			if labels[q] != -2 {
				continue
			}
			labels[q] = clusterID
			qNeighbors := regionQuery(points, q, eps)
			if len(qNeighbors) >= minPts {
				seeds = append(seeds, qNeighbors...)
			}
		}
		clusterID++
	}
	return labels
}

func regionQuery(points [][]float64, idx int, eps float64) []int {
	var neighbors []int
	for i := range points {
		if euclideanDist(points[idx], points[i]) <= eps {
			neighbors = append(neighbors, i)
		}
	}
	return neighbors
}

func euclideanDist(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		if i < len(b) {
			d := a[i] - b[i]
			sum += d * d
		}
	}
	return math.Sqrt(sum)
}

func anomalyScoreToSeverity(score float64) domain.IncidentSeverity {
	switch {
	case score >= 0.9:
		return domain.IncidentSeveritySEV1
	case score >= 0.8:
		return domain.IncidentSeveritySEV2
	case score >= 0.7:
		return domain.IncidentSeveritySEV3
	default:
		return domain.IncidentSeveritySEV4
	}
}

type queueVector struct {
	queue  domain.Queue
	vector []float64
}
