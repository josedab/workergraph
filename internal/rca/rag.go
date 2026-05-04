// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// RAGConfig configures the retrieval-augmented generation pipeline.
type RAGConfig struct {
	MaxSimilar      int     `yaml:"max_similar" json:"max_similar"`
	MinSimilarity   float64 `yaml:"min_similarity" json:"min_similarity"`
	EmbeddingDim    int     `yaml:"embedding_dim" json:"embedding_dim"`
	IndexTTL        time.Duration `yaml:"index_ttl" json:"index_ttl"`
}

// DefaultRAGConfig returns sensible defaults.
func DefaultRAGConfig() RAGConfig {
	return RAGConfig{
		MaxSimilar:    5,
		MinSimilarity: 0.3,
		EmbeddingDim:  64,
		IndexTTL:      24 * time.Hour,
	}
}

// IncidentEmbedding stores a resolved incident with its text embedding.
type IncidentEmbedding struct {
	IncidentID   string    `json:"incident_id"`
	IncidentType string    `json:"incident_type"`
	RootCause    string    `json:"root_cause"`
	Resolution   string    `json:"resolution"`
	Embedding    []float64 `json:"embedding"`
	IndexedAt    time.Time `json:"indexed_at"`
	Feedback     *Feedback `json:"feedback,omitempty"`
}

// SimilarIncident represents a retrieved similar past incident.
type SimilarIncident struct {
	IncidentID   string  `json:"incident_id"`
	IncidentType string  `json:"incident_type"`
	RootCause    string  `json:"root_cause"`
	Resolution   string  `json:"resolution"`
	Similarity   float64 `json:"similarity"`
	WasAccurate  bool    `json:"was_accurate"`
}

// RAGPipeline indexes resolved incidents and retrieves similar ones for context.
type RAGPipeline struct {
	mu    sync.RWMutex
	cfg   RAGConfig
	index map[string]*IncidentEmbedding
}

// NewRAGPipeline creates a RAG pipeline for incident retrieval.
func NewRAGPipeline(cfg RAGConfig) *RAGPipeline {
	return &RAGPipeline{
		cfg:   cfg,
		index: make(map[string]*IncidentEmbedding),
	}
}

// Index adds a resolved incident to the retrieval index.
func (rp *RAGPipeline) Index(incidentID, incidentType, rootCause, resolution string, feedback *Feedback) {
	rp.mu.Lock()
	defer rp.mu.Unlock()

	embedding := textToEmbedding(rootCause+" "+resolution+" "+incidentType, rp.cfg.EmbeddingDim)
	rp.index[incidentID] = &IncidentEmbedding{
		IncidentID:   incidentID,
		IncidentType: incidentType,
		RootCause:    rootCause,
		Resolution:   resolution,
		Embedding:    embedding,
		IndexedAt:    time.Now().UTC(),
		Feedback:     feedback,
	}
}

// Retrieve finds the top-N most similar past incidents for the given context.
func (rp *RAGPipeline) Retrieve(actx AnalysisContext) []SimilarIncident {
	rp.mu.RLock()
	defer rp.mu.RUnlock()

	if len(rp.index) == 0 {
		return nil
	}

	queryText := actx.IncidentType
	for _, s := range actx.Signals {
		queryText += " " + s.Summary
	}
	queryEmb := textToEmbedding(queryText, rp.cfg.EmbeddingDim)

	type scored struct {
		entry *IncidentEmbedding
		score float64
	}

	var candidates []scored
	for _, entry := range rp.index {
		if entry.IncidentID == actx.IncidentID {
			continue
		}
		sim := cosineSim(queryEmb, entry.Embedding)

		// Boost for same incident type
		if entry.IncidentType == actx.IncidentType {
			sim = math.Min(1.0, sim+0.15)
		}
		// Boost for incidents with positive feedback
		if entry.Feedback != nil && entry.Feedback.Rating == RatingAccurate {
			sim = math.Min(1.0, sim+0.1)
		}

		if sim >= rp.cfg.MinSimilarity {
			candidates = append(candidates, scored{entry: entry, score: sim})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	limit := rp.cfg.MaxSimilar
	if limit > len(candidates) {
		limit = len(candidates)
	}

	result := make([]SimilarIncident, limit)
	for i := 0; i < limit; i++ {
		c := candidates[i]
		wasAccurate := false
		if c.entry.Feedback != nil && c.entry.Feedback.Rating == RatingAccurate {
			wasAccurate = true
		}
		result[i] = SimilarIncident{
			IncidentID:   c.entry.IncidentID,
			IncidentType: c.entry.IncidentType,
			RootCause:    c.entry.RootCause,
			Resolution:   c.entry.Resolution,
			Similarity:   math.Round(c.score*100) / 100,
			WasAccurate:  wasAccurate,
		}
	}
	return result
}

// Size returns the number of indexed incidents.
func (rp *RAGPipeline) Size() int {
	rp.mu.RLock()
	defer rp.mu.RUnlock()
	return len(rp.index)
}

// Compact removes entries older than the configured TTL.
func (rp *RAGPipeline) Compact() int {
	rp.mu.Lock()
	defer rp.mu.Unlock()

	cutoff := time.Now().Add(-rp.cfg.IndexTTL)
	removed := 0
	for id, entry := range rp.index {
		if entry.IndexedAt.Before(cutoff) {
			delete(rp.index, id)
			removed++
		}
	}
	return removed
}

// textToEmbedding creates a simple bag-of-words style embedding vector.
// In production, this would call an embedding API (OpenAI, Cohere, etc.).
func textToEmbedding(text string, dim int) []float64 {
	if dim <= 0 {
		dim = 64
	}
	embedding := make([]float64, dim)
	words := strings.Fields(strings.ToLower(text))
	for _, word := range words {
		h := fnvHash(word)
		idx := h % uint32(dim)
		if h%2 == 0 {
			embedding[idx] += 1.0
		} else {
			embedding[idx] -= 1.0
		}
	}
	// Normalize
	var norm float64
	for _, v := range embedding {
		norm += v * v
	}
	if norm > 0 {
		norm = math.Sqrt(norm)
		for i := range embedding {
			embedding[i] /= norm
		}
	}
	return embedding
}

func fnvHash(s string) uint32 {
	h := uint32(2166136261)
	for _, c := range s {
		h ^= uint32(c)
		h *= 16777619
	}
	return h
}

func cosineSim(a, b []float64) float64 {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	if minLen == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := 0; i < minLen; i++ {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}
