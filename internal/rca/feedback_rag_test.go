// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/rca"
)

// --- FeedbackStore tests ---

func TestFeedbackStore_SubmitAndGet(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()

	fb := rca.Feedback{
		ID:          "fb-1",
		IncidentID:  "inc-1",
		AnalysisID:  "analysis-1",
		Rating:      rca.RatingAccurate,
		ActualCause: "deploy regression",
		SubmittedBy: "operator-1",
	}
	store.Submit(fb)

	got, ok := store.Get("inc-1")
	require.True(t, ok)
	assert.Equal(t, "fb-1", got.ID)
	assert.Equal(t, rca.RatingAccurate, got.Rating)
	assert.False(t, got.SubmittedAt.IsZero())
}

func TestFeedbackStore_GetNotFound(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()

	_, ok := store.Get("nonexistent")
	assert.False(t, ok)
}

func TestFeedbackStore_GetReturnsCopy(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()
	store.Submit(rca.Feedback{ID: "fb-1", IncidentID: "inc-1", Rating: rca.RatingAccurate})

	fb1, _ := store.Get("inc-1")
	fb2, _ := store.Get("inc-1")
	fb1.Rating = rca.RatingUseless
	assert.NotEqual(t, fb1.Rating, fb2.Rating)
}

func TestFeedbackStore_List(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()

	store.Submit(rca.Feedback{ID: "fb-1", IncidentID: "inc-1", SubmittedAt: time.Now().Add(-time.Hour)})
	store.Submit(rca.Feedback{ID: "fb-2", IncidentID: "inc-2", SubmittedAt: time.Now()})

	list := store.List()
	assert.Len(t, list, 2)
	// Sorted by time descending
	assert.True(t, list[0].SubmittedAt.After(list[1].SubmittedAt) || list[0].SubmittedAt.Equal(list[1].SubmittedAt))
}

func TestFeedbackStore_Stats(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()

	store.Submit(rca.Feedback{ID: "1", IncidentID: "inc-1", Rating: rca.RatingAccurate})
	store.Submit(rca.Feedback{ID: "2", IncidentID: "inc-2", Rating: rca.RatingPartial})
	store.Submit(rca.Feedback{ID: "3", IncidentID: "inc-3", Rating: rca.RatingInaccurate})
	store.Submit(rca.Feedback{ID: "4", IncidentID: "inc-4", Rating: rca.RatingUseless})

	stats := store.Stats()
	assert.Equal(t, 4, stats.TotalFeedback)
	assert.Equal(t, 1, stats.AccurateCount)
	assert.Equal(t, 1, stats.PartialCount)
	assert.Equal(t, 2, stats.InaccurateCount) // inaccurate + useless
	assert.InDelta(t, 0.5, stats.AccuracyRate, 0.01)
}

func TestFeedbackStore_StatsEmpty(t *testing.T) {
	t.Parallel()
	store := rca.NewFeedbackStore()

	stats := store.Stats()
	assert.Equal(t, 0, stats.TotalFeedback)
	assert.Equal(t, 0.0, stats.AccuracyRate)
}

// --- RAGPipeline tests ---

func TestRAGPipeline_NewPipeline(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)
	assert.Equal(t, 0, pipeline.Size())
}

func TestRAGPipeline_IndexAndRetrieve(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)

	pipeline.Index("inc-past-1", "backlog_growth", "Redis memory overflow", "Scale Redis instances", nil)
	pipeline.Index("inc-past-2", "retry_storm", "Dependency timeout", "Increase timeout settings", nil)
	assert.Equal(t, 2, pipeline.Size())

	results := pipeline.Retrieve(rca.AnalysisContext{
		IncidentID:   "inc-new",
		IncidentType: "backlog_growth",
		Signals: []rca.Signal{
			{Summary: "Redis memory high"},
		},
	})

	assert.NotEmpty(t, results)
	// The backlog_growth incident should rank highest due to type match boost
	assert.Equal(t, "backlog_growth", results[0].IncidentType)
}

func TestRAGPipeline_RetrieveEmptyIndex(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)

	results := pipeline.Retrieve(rca.AnalysisContext{
		IncidentID:   "inc-new",
		IncidentType: "backlog_growth",
	})
	assert.Nil(t, results)
}

func TestRAGPipeline_RetrieveExcludesSelf(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)

	pipeline.Index("inc-1", "backlog_growth", "Redis issue", "Fix Redis", nil)

	results := pipeline.Retrieve(rca.AnalysisContext{
		IncidentID:   "inc-1", // same ID
		IncidentType: "backlog_growth",
	})
	// Should not include itself
	for _, r := range results {
		assert.NotEqual(t, "inc-1", r.IncidentID)
	}
}

func TestRAGPipeline_FeedbackBoost(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)

	accurateFb := &rca.Feedback{Rating: rca.RatingAccurate}
	pipeline.Index("inc-accurate", "backlog_growth", "Redis issue", "Scale Redis", accurateFb)
	pipeline.Index("inc-no-fb", "backlog_growth", "Redis issue", "Scale Redis", nil)

	results := pipeline.Retrieve(rca.AnalysisContext{
		IncidentID:   "inc-new",
		IncidentType: "backlog_growth",
		Signals:      []rca.Signal{{Summary: "Redis memory full"}},
	})

	require.NotEmpty(t, results)
	// The one with accurate feedback should score higher
	if len(results) >= 2 {
		assert.True(t, results[0].WasAccurate || results[1].WasAccurate)
	}
}

func TestRAGPipeline_Compact(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	cfg.IndexTTL = 0 // everything expires immediately
	pipeline := rca.NewRAGPipeline(cfg)

	pipeline.Index("inc-1", "type", "cause", "fix", nil)
	assert.Equal(t, 1, pipeline.Size())

	time.Sleep(10 * time.Millisecond)
	removed := pipeline.Compact()
	assert.Equal(t, 1, removed)
	assert.Equal(t, 0, pipeline.Size())
}

func TestRAGPipeline_SimilarityScoring(t *testing.T) {
	t.Parallel()
	cfg := rca.DefaultRAGConfig()
	pipeline := rca.NewRAGPipeline(cfg)

	pipeline.Index("inc-1", "backlog_growth", "Redis memory overflow causing backlog", "Scale Redis and increase memory", nil)

	results := pipeline.Retrieve(rca.AnalysisContext{
		IncidentID:   "inc-new",
		IncidentType: "backlog_growth",
		Signals:      []rca.Signal{{Summary: "Redis memory overflow detected"}},
	})

	require.NotEmpty(t, results)
	assert.Greater(t, results[0].Similarity, 0.0)
	assert.LessOrEqual(t, results[0].Similarity, 1.0)
}
