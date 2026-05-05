// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// AnomalyFingerprint represents a recorded anomaly pattern for similarity matching.
type AnomalyFingerprint struct {
	ID             string             `json:"id"`
	DetectorType   domain.IncidentType `json:"detector_type"`
	Severity       domain.IncidentSeverity `json:"severity"`
	MetricShape    []float64          `json:"metric_shape"`
	QueuePatterns  []string           `json:"queue_patterns"`
	Timing         FingerprintTiming  `json:"timing"`
	PlaybookID     string             `json:"playbook_id,omitempty"`
	PlaybookName   string             `json:"playbook_name,omitempty"`
	SuccessCount   int                `json:"success_count"`
	FailureCount   int                `json:"failure_count"`
	LastMatchedAt  time.Time          `json:"last_matched_at,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
}

// FingerprintTiming captures temporal characteristics of an anomaly.
type FingerprintTiming struct {
	DayOfWeek   int     `json:"day_of_week"`
	HourOfDay   int     `json:"hour_of_day"`
	DurationAvg float64 `json:"duration_avg_seconds"`
}

// PlaybookSuggestion represents a suggested playbook with confidence score.
type PlaybookSuggestion struct {
	PlaybookID    string  `json:"playbook_id"`
	PlaybookName  string  `json:"playbook_name"`
	Confidence    float64 `json:"confidence"`
	FingerprintID string  `json:"fingerprint_id"`
	MatchScore    float64 `json:"match_score"`
	SuccessRate   float64 `json:"success_rate"`
}

// FingerprintLibrary stores anomaly fingerprints and performs similarity matching.
type FingerprintLibrary struct {
	mu                sync.RWMutex
	fingerprints      map[string]*AnomalyFingerprint
	confidenceThreshold float64
}

// NewFingerprintLibrary creates a new fingerprint library.
func NewFingerprintLibrary(confidenceThreshold float64) *FingerprintLibrary {
	if confidenceThreshold <= 0 {
		confidenceThreshold = 0.7
	}
	return &FingerprintLibrary{
		fingerprints:      make(map[string]*AnomalyFingerprint),
		confidenceThreshold: confidenceThreshold,
	}
}

// Record adds or updates an anomaly fingerprint from an incident.
func (fl *FingerprintLibrary) Record(inc domain.Incident, metricShape []float64, playbookID, playbookName string) string {
	fl.mu.Lock()
	defer fl.mu.Unlock()

	fpID := fmt.Sprintf("afp_%s_%s", inc.IncType, inc.Fingerprint)
	existing, ok := fl.fingerprints[fpID]
	if ok {
		existing.SuccessCount++
		existing.LastMatchedAt = time.Now()
		if playbookID != "" {
			existing.PlaybookID = playbookID
			existing.PlaybookName = playbookName
		}
		return fpID
	}

	now := time.Now()
	fl.fingerprints[fpID] = &AnomalyFingerprint{
		ID:           fpID,
		DetectorType: inc.IncType,
		Severity:     inc.Severity,
		MetricShape:  metricShape,
		QueuePatterns: inc.QueueIDs,
		Timing: FingerprintTiming{
			DayOfWeek: int(now.Weekday()),
			HourOfDay: now.Hour(),
		},
		PlaybookID:   playbookID,
		PlaybookName: playbookName,
		SuccessCount: 1,
		CreatedAt:    now,
	}
	return fpID
}

// RecordFailure records a playbook execution failure for a fingerprint.
func (fl *FingerprintLibrary) RecordFailure(fpID string) {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fp, ok := fl.fingerprints[fpID]; ok {
		fp.FailureCount++
	}
}

// Match finds similar fingerprints for an incident and suggests playbooks.
func (fl *FingerprintLibrary) Match(inc domain.Incident, metricShape []float64) []PlaybookSuggestion {
	fl.mu.RLock()
	defer fl.mu.RUnlock()

	type scored struct {
		fp    *AnomalyFingerprint
		score float64
	}

	var candidates []scored
	for _, fp := range fl.fingerprints {
		if fp.PlaybookID == "" {
			continue
		}
		score := fl.computeSimilarity(inc, metricShape, fp)
		if score >= fl.confidenceThreshold {
			candidates = append(candidates, scored{fp: fp, score: score})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	suggestions := make([]PlaybookSuggestion, 0, len(candidates))
	for _, c := range candidates {
		successRate := 0.0
		total := c.fp.SuccessCount + c.fp.FailureCount
		if total > 0 {
			successRate = float64(c.fp.SuccessCount) / float64(total)
		}
		confidence := c.score * successRate
		if confidence < fl.confidenceThreshold {
			continue
		}
		suggestions = append(suggestions, PlaybookSuggestion{
			PlaybookID:    c.fp.PlaybookID,
			PlaybookName:  c.fp.PlaybookName,
			Confidence:    confidence,
			FingerprintID: c.fp.ID,
			MatchScore:    c.score,
			SuccessRate:   successRate,
		})
	}

	return suggestions
}

// ListFingerprints returns all fingerprints in the library.
func (fl *FingerprintLibrary) ListFingerprints() []AnomalyFingerprint {
	fl.mu.RLock()
	defer fl.mu.RUnlock()

	result := make([]AnomalyFingerprint, 0, len(fl.fingerprints))
	for _, fp := range fl.fingerprints {
		result = append(result, *fp)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].SuccessCount > result[j].SuccessCount
	})
	return result
}

// GetFingerprint returns a specific fingerprint.
func (fl *FingerprintLibrary) GetFingerprint(id string) (*AnomalyFingerprint, bool) {
	fl.mu.RLock()
	defer fl.mu.RUnlock()
	fp, ok := fl.fingerprints[id]
	if !ok {
		return nil, false
	}
	cp := *fp
	return &cp, true
}

// CausalChain groups related alerts by their causal chain using queue dependency graphs.
type CausalChain struct {
	ID             string    `json:"id"`
	RootIncidentID string    `json:"root_incident_id"`
	AlertIDs       []string  `json:"alert_ids"`
	QueueIDs       []string  `json:"queue_ids"`
	Severity       string    `json:"severity"`
	CreatedAt      time.Time `json:"created_at"`
}

// CausalChainDetector groups alerts by causal chain using temporal and queue analysis.
type CausalChainDetector struct {
	mu     sync.RWMutex
	chains map[string]*CausalChain
	window time.Duration
}

// NewCausalChainDetector creates a causal chain detector.
func NewCausalChainDetector(window time.Duration) *CausalChainDetector {
	if window <= 0 {
		window = 10 * time.Minute
	}
	return &CausalChainDetector{
		chains: make(map[string]*CausalChain),
		window: window,
	}
}

// GroupAlert assigns an incident to a causal chain based on queue overlap and timing.
func (ccd *CausalChainDetector) GroupAlert(inc domain.Incident) string {
	ccd.mu.Lock()
	defer ccd.mu.Unlock()

	// Find existing chain with overlapping queues within the time window
	for id, chain := range ccd.chains {
		if time.Since(chain.CreatedAt) > ccd.window {
			continue
		}
		if hasQueueOverlap(inc.QueueIDs, chain.QueueIDs) {
			chain.AlertIDs = append(chain.AlertIDs, inc.ID)
			// Merge queue IDs
			for _, qid := range inc.QueueIDs {
				if !contains(chain.QueueIDs, qid) {
					chain.QueueIDs = append(chain.QueueIDs, qid)
				}
			}
			return id
		}
	}

	// Create new chain
	chainID := fmt.Sprintf("chain_%s_%d", inc.ID, time.Now().UnixNano()%10000)
	ccd.chains[chainID] = &CausalChain{
		ID:             chainID,
		RootIncidentID: inc.ID,
		AlertIDs:       []string{inc.ID},
		QueueIDs:       inc.QueueIDs,
		Severity:       string(inc.Severity),
		CreatedAt:      time.Now().UTC(),
	}
	return chainID
}

// ListChains returns all active causal chains.
func (ccd *CausalChainDetector) ListChains() []CausalChain {
	ccd.mu.RLock()
	defer ccd.mu.RUnlock()
	result := make([]CausalChain, 0, len(ccd.chains))
	for _, c := range ccd.chains {
		result = append(result, *c)
	}
	return result
}

// GetChain returns a specific chain by ID.
func (ccd *CausalChainDetector) GetChain(id string) (*CausalChain, bool) {
	ccd.mu.RLock()
	defer ccd.mu.RUnlock()
	c, ok := ccd.chains[id]
	if !ok {
		return nil, false
	}
	cp := *c
	return &cp, true
}

func hasQueueOverlap(a, b []string) bool {
	set := make(map[string]bool, len(a))
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		if set[s] {
			return true
		}
	}
	return false
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func (fl *FingerprintLibrary) computeSimilarity(inc domain.Incident, metricShape []float64, fp *AnomalyFingerprint) float64 {
	var score float64
	weights := 0.0

	// Type match: exact match = 0.3
	if inc.IncType == fp.DetectorType {
		score += 0.3
	}
	weights += 0.3

	// Severity match: exact = 0.15, adjacent = 0.10
	if inc.Severity == fp.Severity {
		score += 0.15
	} else if absSevDiff(inc.Severity, fp.Severity) <= 1 {
		score += 0.10
	}
	weights += 0.15

	// Queue pattern overlap: Jaccard similarity * 0.2
	if len(inc.QueueIDs) > 0 && len(fp.QueuePatterns) > 0 {
		overlap := queueOverlap(inc.QueueIDs, fp.QueuePatterns)
		score += overlap * 0.2
	}
	weights += 0.2

	// Metric shape similarity: cosine similarity * 0.25
	if len(metricShape) > 0 && len(fp.MetricShape) > 0 {
		cs := cosineSimilarity(metricShape, fp.MetricShape)
		score += cs * 0.25
	}
	weights += 0.25

	// Temporal similarity: same day/hour = 0.1
	now := time.Now()
	if int(now.Weekday()) == fp.Timing.DayOfWeek {
		score += 0.05
	}
	if absInt(now.Hour()-fp.Timing.HourOfDay) <= 2 {
		score += 0.05
	}
	weights += 0.1

	if weights == 0 {
		return 0
	}
	return score / weights
}

func cosineSimilarity(a, b []float64) float64 {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	if minLen == 0 {
		return 0
	}

	var dotProduct, normA, normB float64
	for i := 0; i < minLen; i++ {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}
	return dotProduct / (math.Sqrt(normA) * math.Sqrt(normB))
}

func queueOverlap(a, b []string) float64 {
	setA := make(map[string]bool, len(a))
	for _, s := range a {
		setA[s] = true
	}
	intersection := 0
	for _, s := range b {
		if setA[s] {
			intersection++
		}
	}
	union := len(setA)
	for _, s := range b {
		if !setA[s] {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

func absSevDiff(a, b domain.IncidentSeverity) int {
	return absInt(severityRank(a) - severityRank(b))
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
