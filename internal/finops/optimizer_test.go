// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package finops

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func setupOptimizer(t *testing.T, queues []domain.Queue, workers []domain.Worker) *CostOptimizer {
	t.Helper()
	ctx := context.Background()
	s := memory.NewStore()
	for _, q := range queues {
		if err := s.UpsertQueue(ctx, q); err != nil {
			t.Fatalf("setup queue: %v", err)
		}
	}
	for _, w := range workers {
		if err := s.UpsertWorker(ctx, w); err != nil {
			t.Fatalf("setup worker: %v", err)
		}
	}
	ce := NewCostEngine(nil, s, s, s)
	if err := ce.ComputeAll(ctx); err != nil {
		t.Fatalf("compute all: %v", err)
	}
	return NewCostOptimizer(ce, s, s, DefaultOptimizerConfig())
}

func TestAnalyze_RightSize(t *testing.T) {
	// 4 workers with low occupancy → should trigger right-sizing
	queues := []domain.Queue{{ID: "q1", Name: "test-q", BacklogDepth: 5, RetryRate: 0.5, RiskScore: 50}}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.1},
		{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.2},
		{ID: "w3", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.15},
		{ID: "w4", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.1},
	}
	opt := setupOptimizer(t, queues, workers)

	if err := opt.Analyze(context.Background()); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	recs := opt.ListRecommendations()
	found := false
	for _, r := range recs {
		if r.Type == "right_size" && r.QueueID == "q1" {
			found = true
			if r.Status != "pending" {
				t.Errorf("status = %s, want pending", r.Status)
			}
			if r.AnnualSaving <= 0 {
				t.Errorf("annual saving should be positive, got %f", r.AnnualSaving)
			}
		}
	}
	if !found {
		t.Error("expected right_size recommendation for q1")
	}
}

func TestAnalyze_Consolidate(t *testing.T) {
	// 1 worker, low backlog → consolidation candidate
	queues := []domain.Queue{{ID: "q1", Name: "low-q", BacklogDepth: 2, RetryRate: 0.5, RiskScore: 50}}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.5},
	}
	opt := setupOptimizer(t, queues, workers)

	if err := opt.Analyze(context.Background()); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	recs := opt.ListRecommendations()
	found := false
	for _, r := range recs {
		if r.Type == "consolidate" && r.QueueID == "q1" {
			found = true
			if r.Priority != "low" {
				t.Errorf("priority = %s, want low", r.Priority)
			}
		}
	}
	if !found {
		t.Error("expected consolidate recommendation for q1")
	}
}

func TestAnalyze_SpotInstance(t *testing.T) {
	// Low retry rate and low risk → spot candidate
	queues := []domain.Queue{{ID: "q1", Name: "safe-q", BacklogDepth: 100, RetryRate: 0.05, RiskScore: 10}}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.8},
		{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.7},
		{ID: "w3", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.9},
	}
	opt := setupOptimizer(t, queues, workers)

	if err := opt.Analyze(context.Background()); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	recs := opt.ListRecommendations()
	found := false
	for _, r := range recs {
		if r.Type == "spot_instance" && r.QueueID == "q1" {
			found = true
			if r.Confidence != 0.65 {
				t.Errorf("confidence = %f, want 0.65", r.Confidence)
			}
		}
	}
	if !found {
		t.Error("expected spot_instance recommendation for q1")
	}
}

func TestAnalyze_IdleCleanup(t *testing.T) {
	// Mostly idle workers → idle cleanup
	queues := []domain.Queue{{ID: "q1", Name: "idle-q", BacklogDepth: 100, RetryRate: 0.5, RiskScore: 50}}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusIdle, Occupancy: 0.0},
		{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusIdle, Occupancy: 0.05},
		{ID: "w3", PoolID: "q1", Status: domain.WorkerStatusIdle, Occupancy: 0.1},
		{ID: "w4", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.9},
	}
	opt := setupOptimizer(t, queues, workers)

	if err := opt.Analyze(context.Background()); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	recs := opt.ListRecommendations()
	found := false
	for _, r := range recs {
		if r.Type == "idle_cleanup" && r.QueueID == "q1" {
			found = true
			if r.Confidence != 0.85 {
				t.Errorf("confidence = %f, want 0.85", r.Confidence)
			}
		}
	}
	if !found {
		t.Error("expected idle_cleanup recommendation for q1")
	}
}

func TestAnalyze_NoRecommendations(t *testing.T) {
	// Well-utilized workers, high retry rate, high risk → no recommendations
	queues := []domain.Queue{{ID: "q1", Name: "healthy-q", BacklogDepth: 100, RetryRate: 0.5, RiskScore: 80}}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.8},
		{ID: "w2", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.7},
		{ID: "w3", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.9},
	}
	opt := setupOptimizer(t, queues, workers)

	if err := opt.Analyze(context.Background()); err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	recs := opt.ListRecommendations()
	if len(recs) != 0 {
		t.Errorf("expected 0 recommendations, got %d: %+v", len(recs), recs)
	}
}

func TestAcceptRecommendation(t *testing.T) {
	queues := []domain.Queue{{ID: "q1", Name: "q", BacklogDepth: 2, RetryRate: 0.05, RiskScore: 10}}
	workers := []domain.Worker{{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.5}}
	opt := setupOptimizer(t, queues, workers)
	opt.Analyze(context.Background())

	recs := opt.ListRecommendations()
	if len(recs) == 0 {
		t.Fatal("expected at least one recommendation")
	}

	recID := recs[0].ID
	if err := opt.AcceptRecommendation(recID, "user@test.com"); err != nil {
		t.Fatalf("AcceptRecommendation: %v", err)
	}

	updated := opt.ListRecommendations()
	for _, r := range updated {
		if r.ID == recID {
			if r.Status != "accepted" {
				t.Errorf("status = %s, want accepted", r.Status)
			}
			if r.AcceptedBy != "user@test.com" {
				t.Errorf("accepted_by = %s, want user@test.com", r.AcceptedBy)
			}
			if r.AcceptedAt.IsZero() {
				t.Error("accepted_at should be set")
			}
		}
	}

	// Accept non-existent recommendation
	if err := opt.AcceptRecommendation("nonexistent", "user"); err == nil {
		t.Error("expected error for nonexistent recommendation")
	}
}

func TestRejectRecommendation(t *testing.T) {
	queues := []domain.Queue{{ID: "q1", Name: "q", BacklogDepth: 2, RetryRate: 0.05, RiskScore: 10}}
	workers := []domain.Worker{{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.5}}
	opt := setupOptimizer(t, queues, workers)
	opt.Analyze(context.Background())

	recs := opt.ListRecommendations()
	if len(recs) == 0 {
		t.Fatal("expected at least one recommendation")
	}

	recID := recs[0].ID
	if err := opt.RejectRecommendation(recID); err != nil {
		t.Fatalf("RejectRecommendation: %v", err)
	}

	for _, r := range opt.ListRecommendations() {
		if r.ID == recID {
			if r.Status != "rejected" {
				t.Errorf("status = %s, want rejected", r.Status)
			}
		}
	}

	// Reject non-existent recommendation
	if err := opt.RejectRecommendation("nonexistent"); err == nil {
		t.Error("expected error for nonexistent recommendation")
	}
}

func TestGetSavingsSummary(t *testing.T) {
	queues := []domain.Queue{
		{ID: "q1", Name: "q1", BacklogDepth: 2, RetryRate: 0.05, RiskScore: 10},
		{ID: "q2", Name: "q2", BacklogDepth: 3, RetryRate: 0.01, RiskScore: 5},
	}
	workers := []domain.Worker{
		{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.5},
		{ID: "w2", PoolID: "q2", Status: domain.WorkerStatusBusy, Occupancy: 0.5},
	}
	opt := setupOptimizer(t, queues, workers)
	opt.Analyze(context.Background())

	recs := opt.ListRecommendations()
	if len(recs) < 2 {
		t.Fatalf("expected at least 2 recommendations, got %d", len(recs))
	}

	// Accept first, reject second
	opt.AcceptRecommendation(recs[0].ID, "admin")
	opt.RejectRecommendation(recs[1].ID)

	summary := opt.GetSavingsSummary()
	if summary.AcceptedCount != 1 {
		t.Errorf("accepted = %d, want 1", summary.AcceptedCount)
	}
	if summary.RejectedCount != 1 {
		t.Errorf("rejected = %d, want 1", summary.RejectedCount)
	}
	if summary.AcceptanceRate != 50.0 {
		t.Errorf("acceptance rate = %f, want 50.0", summary.AcceptanceRate)
	}
	if summary.TotalRecommendations != len(recs) {
		t.Errorf("total = %d, want %d", summary.TotalRecommendations, len(recs))
	}
	if summary.TrackingSince.IsZero() {
		t.Error("tracking_since should be set")
	}
}

func TestStaleRecommendationClearing(t *testing.T) {
	ctx := context.Background()
	s := memory.NewStore()
	s.UpsertQueue(ctx, domain.Queue{ID: "q1", Name: "q1", BacklogDepth: 2, RetryRate: 0.05, RiskScore: 10})
	s.UpsertWorker(ctx, domain.Worker{ID: "w1", PoolID: "q1", Status: domain.WorkerStatusBusy, Occupancy: 0.5})

	ce := NewCostEngine(nil, s, s, s)
	ce.ComputeAll(ctx)
	opt := NewCostOptimizer(ce, s, s, DefaultOptimizerConfig())

	// Manually inject a stale pending recommendation
	opt.mu.Lock()
	opt.recommendations = append(opt.recommendations, Recommendation{
		ID:        "stale-1",
		Type:      "consolidate",
		QueueID:   "old-queue",
		Status:    "pending",
		CreatedAt: time.Now().Add(-25 * time.Hour), // older than 24h
	})
	// Also inject a recent pending one
	opt.recommendations = append(opt.recommendations, Recommendation{
		ID:        "fresh-1",
		Type:      "consolidate",
		QueueID:   "new-queue",
		Status:    "pending",
		CreatedAt: time.Now().Add(-1 * time.Hour), // recent
	})
	// And an accepted (non-pending) old one that should be kept
	opt.recommendations = append(opt.recommendations, Recommendation{
		ID:        "accepted-old",
		Type:      "spot_instance",
		QueueID:   "some-queue",
		Status:    "accepted",
		CreatedAt: time.Now().Add(-48 * time.Hour),
	})
	opt.mu.Unlock()

	opt.Analyze(ctx)

	recs := opt.ListRecommendations()
	for _, r := range recs {
		if r.ID == "stale-1" {
			t.Error("stale pending recommendation should have been cleared")
		}
	}
	foundFresh, foundAccepted := false, false
	for _, r := range recs {
		if r.ID == "fresh-1" {
			foundFresh = true
		}
		if r.ID == "accepted-old" {
			foundAccepted = true
		}
	}
	if !foundFresh {
		t.Error("recent pending recommendation should be kept")
	}
	if !foundAccepted {
		t.Error("accepted recommendation should be kept regardless of age")
	}
}

func TestListRecommendations_SortedByAnnualSaving(t *testing.T) {
	opt := setupOptimizer(t, nil, nil)

	opt.mu.Lock()
	opt.recommendations = []Recommendation{
		{ID: "low", AnnualSaving: 100, Status: "pending"},
		{ID: "high", AnnualSaving: 10000, Status: "pending"},
		{ID: "mid", AnnualSaving: 5000, Status: "pending"},
	}
	opt.mu.Unlock()

	recs := opt.ListRecommendations()
	if len(recs) != 3 {
		t.Fatalf("got %d recs, want 3", len(recs))
	}
	if recs[0].ID != "high" || recs[1].ID != "mid" || recs[2].ID != "low" {
		t.Errorf("not sorted by annual saving: %s, %s, %s", recs[0].ID, recs[1].ID, recs[2].ID)
	}
}

func TestDefaultOptimizerConfig(t *testing.T) {
	cfg := DefaultOptimizerConfig()
	if cfg.IdleThreshold != 0.2 {
		t.Errorf("idle threshold = %f, want 0.2", cfg.IdleThreshold)
	}
	if cfg.ConsolidationThreshold != 2 {
		t.Errorf("consolidation threshold = %d, want 2", cfg.ConsolidationThreshold)
	}
}

func TestNewCostOptimizer_DefaultsOnZeroConfig(t *testing.T) {
	s := memory.NewStore()
	ce := NewCostEngine(nil, s, s, s)
	opt := NewCostOptimizer(ce, s, s, OptimizerConfig{})
	if opt.idleThreshold != 0.2 {
		t.Errorf("idle threshold = %f, want 0.2", opt.idleThreshold)
	}
	if opt.consolidationThreshold != 2 {
		t.Errorf("consolidation threshold = %d, want 2", opt.consolidationThreshold)
	}
	if opt.spotSavingsPercent != 0.6 {
		t.Errorf("spot savings = %f, want 0.6", opt.spotSavingsPercent)
	}
	if opt.rightSizeBuffer != 0.3 {
		t.Errorf("right size buffer = %f, want 0.3", opt.rightSizeBuffer)
	}
}

func TestPriorityFromSaving(t *testing.T) {
	tests := []struct {
		saving float64
		want   string
	}{
		{2.0, "high"},   // 2 * 24 * 365 = 17520 > 10000
		{0.2, "medium"}, // 0.2 * 24 * 365 = 1752 > 1000
		{0.01, "low"},   // 0.01 * 24 * 365 = 87.6 < 1000
	}
	for _, tt := range tests {
		got := priorityFromSaving(tt.saving)
		if got != tt.want {
			t.Errorf("priorityFromSaving(%f) = %s, want %s", tt.saving, got, tt.want)
		}
	}
}

func TestQueueName(t *testing.T) {
	q := domain.Queue{ID: "q-id", Name: "q-name"}
	if got := queueName(q); got != "q-name" {
		t.Errorf("queueName = %s, want q-name", got)
	}
	q.Name = ""
	if got := queueName(q); got != "q-id" {
		t.Errorf("queueName = %s, want q-id", got)
	}
}
