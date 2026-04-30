// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package sampling implements adaptive event sampling strategies to control data volume.
package sampling

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// SampledPayload represents a captured job payload with metadata.
type SampledPayload struct {
	ID           string                 `json:"id"`
	QueueID      string                 `json:"queue_id"`
	JobID        string                 `json:"job_id"`
	JobType      string                 `json:"job_type"`
	Payload      map[string]interface{} `json:"payload"`
	PayloadSize  int                    `json:"payload_size"`
	SampledAt    time.Time              `json:"sampled_at"`
	Redacted     bool                   `json:"redacted"`
	SchemaHash   string                 `json:"schema_hash"`
}

// QueueSamplingConfig defines sampling parameters for a queue.
type QueueSamplingConfig struct {
	QueueID      string  `yaml:"queue_id" json:"queue_id"`
	SampleRate   float64 `yaml:"sample_rate" json:"sample_rate"`
	ReservoirSize int    `yaml:"reservoir_size" json:"reservoir_size"`
}

// SchemaVersion tracks payload schema evolution.
type SchemaVersion struct {
	Hash       string    `json:"hash"`
	Fields     []string  `json:"fields"`
	SampleCount int      `json:"sample_count"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
}

// SizeDistribution holds payload size statistics.
type SizeDistribution struct {
	QueueID    string  `json:"queue_id"`
	Min        int     `json:"min"`
	Max        int     `json:"max"`
	Avg        float64 `json:"avg"`
	P50        int     `json:"p50"`
	P95        int     `json:"p95"`
	P99        int     `json:"p99"`
	TotalCount int     `json:"total_count"`
}

// Engine manages job payload sampling with reservoir sampling and PII redaction.
type Engine struct {
	mu         sync.RWMutex
	configs    map[string]QueueSamplingConfig
	reservoirs map[string][]SampledPayload
	schemas    map[string]map[string]*SchemaVersion // queueID -> hash -> version
	sizes      map[string][]int                     // queueID -> sizes
	redactor   *PIIRedactor
	seq        int64
}

// NewEngine creates a sampling engine.
func NewEngine() *Engine {
	return &Engine{
		configs:    make(map[string]QueueSamplingConfig),
		reservoirs: make(map[string][]SampledPayload),
		schemas:    make(map[string]map[string]*SchemaVersion),
		sizes:      make(map[string][]int),
		redactor:   NewPIIRedactor(),
	}
}

// Configure sets the sampling config for a queue.
func (e *Engine) Configure(cfg QueueSamplingConfig) {
	if cfg.ReservoirSize <= 0 {
		cfg.ReservoirSize = 100
	}
	if cfg.SampleRate <= 0 {
		cfg.SampleRate = 0.01 // 1% default
	}
	if cfg.SampleRate > 1.0 {
		cfg.SampleRate = 1.0
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.configs[cfg.QueueID] = cfg
}

// Sample decides whether to capture a payload and stores it using reservoir sampling.
func (e *Engine) Sample(queueID, jobID, jobType string, payload map[string]interface{}) *SampledPayload {
	e.mu.Lock()
	defer e.mu.Unlock()

	cfg, ok := e.configs[queueID]
	if !ok {
		cfg = QueueSamplingConfig{QueueID: queueID, SampleRate: 0.01, ReservoirSize: 100}
	}

	// Probabilistic sampling
	if rand.Float64() > cfg.SampleRate {
		return nil
	}

	// Track payload size
	raw, err := json.Marshal(payload)
	if err != nil {
		slog.Warn("sampling: failed to marshal payload", "queue", queueID, "error", err)
		return nil
	}
	payloadSize := len(raw)
	e.sizes[queueID] = append(e.sizes[queueID], payloadSize)

	// PII redaction
	redacted := e.redactor.Redact(payload)

	e.seq++
	sample := SampledPayload{
		ID:          fmt.Sprintf("smp_%d_%d", time.Now().UnixNano(), e.seq),
		QueueID:     queueID,
		JobID:       jobID,
		JobType:     jobType,
		Payload:     redacted,
		PayloadSize: payloadSize,
		SampledAt:   time.Now().UTC(),
		Redacted:    true,
		SchemaHash:  computeSchemaHash(payload),
	}

	// Track schema
	if e.schemas[queueID] == nil {
		e.schemas[queueID] = make(map[string]*SchemaVersion)
	}
	sv, exists := e.schemas[queueID][sample.SchemaHash]
	if exists {
		sv.SampleCount++
		sv.LastSeen = sample.SampledAt
	} else {
		e.schemas[queueID][sample.SchemaHash] = &SchemaVersion{
			Hash:        sample.SchemaHash,
			Fields:      extractFields(payload),
			SampleCount: 1,
			FirstSeen:   sample.SampledAt,
			LastSeen:    sample.SampledAt,
		}
	}

	// Reservoir sampling (Algorithm R): maintain a fixed-size representative sample.
	// When the reservoir is not yet full, append directly. Once full, each new item
	// has a decreasing probability of replacing an existing entry, ensuring every
	// item seen so far has an equal chance of being in the reservoir.
	reservoir := e.reservoirs[queueID]
	if len(reservoir) < cfg.ReservoirSize {
		e.reservoirs[queueID] = append(reservoir, sample)
	} else {
		j := rand.IntN(int(e.seq))
		if j < cfg.ReservoirSize {
			e.reservoirs[queueID][j] = sample
		}
	}

	return &sample
}

// GetSamples returns all sampled payloads for a queue.
func (e *Engine) GetSamples(queueID string) []SampledPayload {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := make([]SampledPayload, len(e.reservoirs[queueID]))
	copy(result, e.reservoirs[queueID])
	return result
}

// GetSchemas returns schema versions for a queue.
func (e *Engine) GetSchemas(queueID string) []SchemaVersion {
	e.mu.RLock()
	defer e.mu.RUnlock()
	versions := make([]SchemaVersion, 0)
	for _, sv := range e.schemas[queueID] {
		versions = append(versions, *sv)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].FirstSeen.Before(versions[j].FirstSeen) })
	return versions
}

// GetSizeDistribution computes payload size statistics for a queue.
func (e *Engine) GetSizeDistribution(queueID string) *SizeDistribution {
	e.mu.RLock()
	defer e.mu.RUnlock()

	sizes := e.sizes[queueID]
	if len(sizes) == 0 {
		return &SizeDistribution{QueueID: queueID}
	}

	sorted := make([]int, len(sizes))
	copy(sorted, sizes)
	sort.Ints(sorted)

	sum := 0
	for _, s := range sorted {
		sum += s
	}

	return &SizeDistribution{
		QueueID:    queueID,
		Min:        sorted[0],
		Max:        sorted[len(sorted)-1],
		Avg:        float64(sum) / float64(len(sorted)),
		P50:        percentile(sorted, 0.50),
		P95:        percentile(sorted, 0.95),
		P99:        percentile(sorted, 0.99),
		TotalCount: len(sorted),
	}
}

// percentile returns the value at the given percentile p (0.0–1.0) from a
// pre-sorted slice of integers using nearest-rank interpolation.
func percentile(sorted []int, p float64) int {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// computeSchemaHash produces a deterministic hash for a payload's schema by
// sorting its top-level field names and joining them. Payloads with the same
// set of keys produce the same hash, enabling schema-version tracking.
func computeSchemaHash(payload map[string]interface{}) string {
	fields := extractFields(payload)
	return strings.Join(fields, ",")
}

func extractFields(m map[string]interface{}) []string {
	fields := make([]string, 0, len(m))
	for k := range m {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	return fields
}

// PIIRedactor removes personally identifiable information from payloads.
type PIIRedactor struct {
	fieldPatterns []*regexp.Regexp
	valuePatterns []*regexp.Regexp
}

// NewPIIRedactor creates a redactor with default patterns.
func NewPIIRedactor() *PIIRedactor {
	return &PIIRedactor{
		fieldPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)(email|e-mail|e_mail)`),
			regexp.MustCompile(`(?i)(password|passwd|pwd|secret)`),
			regexp.MustCompile(`(?i)(ssn|social_security|sin)`),
			regexp.MustCompile(`(?i)(credit_card|card_number|ccn|pan)`),
			regexp.MustCompile(`(?i)(phone|tel|mobile|cell)`),
			regexp.MustCompile(`(?i)(address|street|zip|postal)`),
			regexp.MustCompile(`(?i)(token|api_key|apikey|auth)`),
			regexp.MustCompile(`(?i)(dob|date_of_birth|birthday)`),
			regexp.MustCompile(`(?i)(ip_address|ip_addr|remote_addr)`),
			regexp.MustCompile(`(?i)(first_name|last_name|full_name|name)`),
		},
		valuePatterns: []*regexp.Regexp{
			regexp.MustCompile(`[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}`),
			regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`),
			regexp.MustCompile(`\b\d{4}[\s-]?\d{4}[\s-]?\d{4}[\s-]?\d{4}\b`),
		},
	}
}

// Redact returns a copy of the payload with PII fields/values redacted.
func (r *PIIRedactor) Redact(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return nil
	}
	result := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		if r.isFieldSensitive(k) {
			result[k] = "[REDACTED]"
			continue
		}
		switch val := v.(type) {
		case string:
			result[k] = r.redactValue(val)
		case map[string]interface{}:
			result[k] = r.Redact(val)
		default:
			result[k] = v
		}
	}
	return result
}

func (r *PIIRedactor) isFieldSensitive(field string) bool {
	for _, p := range r.fieldPatterns {
		if p.MatchString(field) {
			return true
		}
	}
	return false
}

func (r *PIIRedactor) redactValue(value string) string {
	for _, p := range r.valuePatterns {
		if p.MatchString(value) {
			return "[REDACTED]"
		}
	}
	return value
}
