// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca_test

import (
	"context"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/rca"
)

func TestPatternAnalyze_DeployRegression(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Minute})

	actx := rca.AnalysisContext{
		IncidentID:     "inc-1",
		IncidentType:   "backlog_spike",
		Severity:       "sev2",
		AffectedQueues: []string{"emails"},
		FirstSeenAt:    time.Now().Add(-10 * time.Minute),
		Signals: []rca.Signal{
			{Type: "deploy", Source: "api-service", Summary: "Deployment with regression in error handling causing failure"},
		},
	}

	analysis, err := engine.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if analysis.IncidentID != "inc-1" {
		t.Errorf("expected incident ID inc-1, got %s", analysis.IncidentID)
	}
	if analysis.Provider != "pattern-engine" {
		t.Errorf("expected pattern-engine provider, got %s", analysis.Provider)
	}
	if analysis.Confidence <= 0 {
		t.Errorf("expected positive confidence, got %f", analysis.Confidence)
	}
	if analysis.RootCause == "" {
		t.Error("expected non-empty root cause")
	}
}

func TestPatternAnalyze_RetryStorm(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Minute})

	actx := rca.AnalysisContext{
		IncidentID:   "inc-2",
		IncidentType: "retry_storm",
		Severity:     "sev1",
		Signals: []rca.Signal{
			{Type: "incident", Source: "inc-2", Summary: "Retry storm detected with exponential retry_count growth"},
		},
	}

	analysis, err := engine.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if analysis.Confidence < 0.3 {
		t.Errorf("expected higher confidence for retry_storm match, got %f", analysis.Confidence)
	}
}

func TestPatternAnalyze_NoMatch(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Minute})

	actx := rca.AnalysisContext{
		IncidentID:   "inc-3",
		IncidentType: "unknown_type",
	}

	analysis, err := engine.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	if analysis.Confidence > 0.3 {
		t.Errorf("expected low confidence for no match, got %f", analysis.Confidence)
	}
	if len(analysis.Recommendations) == 0 {
		t.Error("expected recommendations even for unknown incidents")
	}
}

func TestCaching(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Hour})

	actx := rca.AnalysisContext{
		IncidentID:   "inc-cache",
		IncidentType: "retry_storm",
		Signals:      []rca.Signal{{Type: "incident", Summary: "retry storm exponential"}},
	}

	a1, _ := engine.Analyze(context.Background(), actx)
	if a1.Cached {
		t.Error("first call should not be cached")
	}

	a2, _ := engine.Analyze(context.Background(), actx)
	if !a2.Cached {
		t.Error("second call should be cached")
	}
}

func TestAssembleContext(t *testing.T) {
	now := time.Now().UTC()

	incident := domain.Incident{
		ID:          "inc-assemble",
		IncType:     domain.IncidentType("backlog_spike"),
		Severity:    domain.IncidentSeverity("sev2"),
		QueueIDs:    []string{"q1", "q2"},
		FirstSeenAt: now,
		Findings: []domain.Finding{
			{Summary: "Backlog growing rapidly", Confidence: 0.85},
		},
	}

	deployments := []domain.Deployment{
		{Service: "api", SHA: "abc123", Environment: "prod", DeployedAt: now.Add(-5 * time.Minute)},
		{Service: "old-deploy", SHA: "xyz", Environment: "prod", DeployedAt: now.Add(-2 * time.Hour)}, // too old
	}

	dependencies := []domain.Dependency{
		{Name: "postgres", DepType: "database", HealthStatus: "degraded", ErrorRate: 0.15, P95LatencyMs: 500},
		{Name: "redis", DepType: "cache", HealthStatus: "healthy", ErrorRate: 0.01}, // healthy, skipped
	}

	ctx := rca.AssembleContext(incident, deployments, dependencies, nil)

	if ctx.IncidentID != "inc-assemble" {
		t.Errorf("wrong incident ID: %s", ctx.IncidentID)
	}
	if len(ctx.AffectedQueues) != 2 {
		t.Errorf("expected 2 queues, got %d", len(ctx.AffectedQueues))
	}

	// Should have: 1 deploy (recent) + 1 dependency (degraded) + 1 finding = 3 signals
	if len(ctx.Signals) != 3 {
		t.Errorf("expected 3 signals, got %d", len(ctx.Signals))
	}

	deploySignals := 0
	depSignals := 0
	for _, s := range ctx.Signals {
		switch s.Type {
		case "deploy":
			deploySignals++
		case "dependency_change":
			depSignals++
		}
	}
	if deploySignals != 1 {
		t.Errorf("expected 1 deploy signal, got %d", deploySignals)
	}
	if depSignals != 1 {
		t.Errorf("expected 1 dependency signal, got %d", depSignals)
	}
}

func TestAddPattern(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Minute})
	engine.AddPattern(rca.KnownPattern{
		ID:         "custom",
		Type:       "custom",
		Indicators: []string{"custom_indicator", "specific_error"},
		Resolution: "Apply custom fix",
	})

	actx := rca.AnalysisContext{
		IncidentID: "inc-custom",
		Signals:    []rca.Signal{{Type: "incident", Summary: "custom_indicator found with specific_error"}},
	}

	analysis, _ := engine.Analyze(context.Background(), actx)
	if analysis.Confidence < 0.3 {
		t.Errorf("expected match against custom pattern, confidence: %f", analysis.Confidence)
	}
}

func TestConfidenceScoring(t *testing.T) {
	engine := rca.NewEngine(rca.Config{CacheTTL: time.Minute})

	// More signals should boost confidence
	actx := rca.AnalysisContext{
		IncidentID:   "inc-signals",
		IncidentType: "retry_storm",
		Signals: []rca.Signal{
			{Type: "deploy", Summary: "deployment with failure rate increase"},
			{Type: "dependency_change", Summary: "timeout in upstream dependency"},
			{Type: "incident", Summary: "retry storm with exponential retry_count"},
		},
	}

	analysis, _ := engine.Analyze(context.Background(), actx)
	if analysis.Confidence < 0.3 {
		t.Errorf("expected higher confidence with multiple signals, got %f", analysis.Confidence)
	}
}
