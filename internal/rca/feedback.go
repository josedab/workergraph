// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"sort"
	"sync"
	"time"
)

// FeedbackRating indicates operator quality assessment of an RCA result.
type FeedbackRating string

const (
	RatingAccurate   FeedbackRating = "accurate"
	RatingPartial    FeedbackRating = "partial"
	RatingInaccurate FeedbackRating = "inaccurate"
	RatingUseless    FeedbackRating = "useless"
)

// Feedback captures operator feedback on an RCA analysis result.
type Feedback struct {
	ID             string         `json:"id"`
	IncidentID     string         `json:"incident_id"`
	AnalysisID     string         `json:"analysis_id"`
	Rating         FeedbackRating `json:"rating"`
	ActualCause    string         `json:"actual_cause,omitempty"`
	Comments       string         `json:"comments,omitempty"`
	SubmittedBy    string         `json:"submitted_by"`
	SubmittedAt    time.Time      `json:"submitted_at"`
}

// FeedbackStats aggregates RCA quality metrics.
type FeedbackStats struct {
	TotalFeedback  int     `json:"total_feedback"`
	AccurateCount  int     `json:"accurate_count"`
	PartialCount   int     `json:"partial_count"`
	InaccurateCount int    `json:"inaccurate_count"`
	AccuracyRate   float64 `json:"accuracy_rate"`
	AvgConfidence  float64 `json:"avg_confidence"`
}

// FeedbackStore manages RCA feedback for learning loop improvements.
type FeedbackStore struct {
	mu       sync.RWMutex
	feedback map[string]*Feedback // incidentID → feedback
}

// NewFeedbackStore creates a feedback store.
func NewFeedbackStore() *FeedbackStore {
	return &FeedbackStore{
		feedback: make(map[string]*Feedback),
	}
}

// Submit records operator feedback for an RCA analysis.
func (fs *FeedbackStore) Submit(fb Feedback) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fb.SubmittedAt.IsZero() {
		fb.SubmittedAt = time.Now().UTC()
	}
	fs.feedback[fb.IncidentID] = &fb
}

// Get returns feedback for a specific incident.
func (fs *FeedbackStore) Get(incidentID string) (*Feedback, bool) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	fb, ok := fs.feedback[incidentID]
	if !ok {
		return nil, false
	}
	cp := *fb
	return &cp, true
}

// List returns all feedback sorted by submission time descending.
func (fs *FeedbackStore) List() []Feedback {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	result := make([]Feedback, 0, len(fs.feedback))
	for _, fb := range fs.feedback {
		result = append(result, *fb)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].SubmittedAt.After(result[j].SubmittedAt)
	})
	return result
}

// Stats computes aggregate feedback statistics.
func (fs *FeedbackStore) Stats() FeedbackStats {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	stats := FeedbackStats{TotalFeedback: len(fs.feedback)}
	for _, fb := range fs.feedback {
		switch fb.Rating {
		case RatingAccurate:
			stats.AccurateCount++
		case RatingPartial:
			stats.PartialCount++
		case RatingInaccurate, RatingUseless:
			stats.InaccurateCount++
		}
	}
	if stats.TotalFeedback > 0 {
		stats.AccuracyRate = float64(stats.AccurateCount+stats.PartialCount) / float64(stats.TotalFeedback)
	}
	return stats
}
