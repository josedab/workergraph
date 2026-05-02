// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// --- parseLLMResponse internal tests ---

func TestParseLLMResponse_ExtractsRootCauseFromJSON(t *testing.T) {
	t.Parallel()
	content := `{"root_cause":"database connection pool exhaustion","explanation":"Pool reached max","confidence":0.92,"evidence":[{"claim":"connection count at limit","source":"metrics","confidence":0.95}],"recommendations":["increase pool size"]}`

	a := parseLLMResponse(content)
	if a.RootCause != "database connection pool exhaustion" {
		t.Errorf("expected root cause, got %q", a.RootCause)
	}
	if a.Confidence != 0.92 {
		t.Errorf("expected 0.92, got %f", a.Confidence)
	}
	if len(a.Evidence) != 1 {
		t.Errorf("expected 1 evidence, got %d", len(a.Evidence))
	}
}

func TestParseLLMResponse_HandlesMalformedJSON(t *testing.T) {
	t.Parallel()
	a := parseLLMResponse("{this is broken")
	if a.RootCause != "LLM analysis" {
		t.Errorf("expected fallback, got %q", a.RootCause)
	}
	if a.Confidence != 0.5 {
		t.Errorf("expected 0.5, got %f", a.Confidence)
	}
}

func TestParseLLMResponse_StripsCodeFences(t *testing.T) {
	t.Parallel()
	content := "```json\n{\"root_cause\":\"test\"}\n```"
	a := parseLLMResponse(content)
	if a.RootCause != "test" {
		t.Errorf("expected 'test', got %q", a.RootCause)
	}
}

// --- buildPrompt internal tests ---

func TestBuildPrompt_IncludesAllContext(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID:     "inc-bp",
		IncidentType:   "retry_storm",
		Severity:       "sev1",
		AffectedQueues: []string{"q1", "q2"},
		FirstSeenAt:    time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC),
		Signals: []Signal{
			{Type: "deploy", Source: "svc", Summary: "Deployment of svc"},
		},
	}

	prompt := buildPrompt(actx)
	for _, s := range []string{"inc-bp", "retry_storm", "sev1", "q1", "q2", "Deployment of svc", "Correlated Signals"} {
		if !strings.Contains(prompt, s) {
			t.Errorf("prompt missing %q", s)
		}
	}
}

func TestBuildPrompt_NoSignals_SkipsSection(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID:   "inc-ns",
		IncidentType: "unknown",
	}

	prompt := buildPrompt(actx)
	if strings.Contains(prompt, "Correlated Signals") {
		t.Error("should not include signals section when empty")
	}
}

// --- patternMatchScore internal tests ---

func TestPatternMatchScore_FullMatch(t *testing.T) {
	t.Parallel()
	score := patternMatchScore("deploy regression error rate failure rollback", []string{"deploy", "regression", "error rate", "failure", "rollback"})
	if score != 1.0 {
		t.Errorf("expected 1.0, got %f", score)
	}
}

func TestPatternMatchScore_NoMatch(t *testing.T) {
	t.Parallel()
	score := patternMatchScore("some unrelated text", []string{"deploy", "regression"})
	if score != 0.0 {
		t.Errorf("expected 0.0, got %f", score)
	}
}

func TestPatternMatchScore_EmptyIndicators(t *testing.T) {
	t.Parallel()
	score := patternMatchScore("text", []string{})
	if score != 0.0 {
		t.Errorf("expected 0.0, got %f", score)
	}
}

// --- scoreConfidence internal tests ---

func TestScoreConfidence_BoostsWithPatternMatch(t *testing.T) {
	t.Parallel()
	e := NewEngine(DefaultConfig())
	a := &Analysis{RootCause: "deploy regression error rate failure rollback", Confidence: 0.5}
	actx := AnalysisContext{Signals: []Signal{{}, {}, {}}}

	result := e.scoreConfidence(a, actx)
	// +0.15 for pattern match + 0.1 for >=3 signals
	if result.Confidence <= 0.5 {
		t.Errorf("expected boost, got %f", result.Confidence)
	}
}

func TestScoreConfidence_CapsBelow1(t *testing.T) {
	t.Parallel()
	e := NewEngine(DefaultConfig())
	a := &Analysis{RootCause: "deploy regression error rate failure rollback", Confidence: 0.95}
	actx := AnalysisContext{Signals: make([]Signal, 5)}

	result := e.scoreConfidence(a, actx)
	if result.Confidence >= 1.0 {
		t.Errorf("should cap below 1.0, got %f", result.Confidence)
	}
}

func TestScoreConfidence_HalvesWithNoSignals(t *testing.T) {
	t.Parallel()
	e := NewEngine(DefaultConfig())
	a := &Analysis{Confidence: 0.6}
	actx := AnalysisContext{Signals: nil}

	result := e.scoreConfidence(a, actx)
	if result.Confidence > 0.35 {
		t.Errorf("expected halved confidence, got %f", result.Confidence)
	}
}

// --- dependencySeverity internal tests ---

func TestDependencySeverity_AllThresholds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		rate     float64
		expected string
	}{
		{0.6, "critical"},
		{0.51, "critical"},
		{0.5, "high"},
		{0.3, "high"},
		{0.21, "high"},
		{0.2, "medium"},
		{0.1, "medium"},
		{0.05, "low"},
		{0.01, "low"},
		{0.0, "low"},
	}
	for _, tc := range cases {
		got := dependencySeverity(tc.rate)
		if got != tc.expected {
			t.Errorf("dependencySeverity(%f) = %q, want %q", tc.rate, got, tc.expected)
		}
	}
}

// --- Analyze fallback and caching internal tests ---

func TestAnalyze_FallsBackOnNoAPIKey(t *testing.T) {
	t.Parallel()
	e := NewEngine(Config{CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "fb-1", IncidentType: "retry_storm"}

	a, err := e.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Provider != "pattern-engine" {
		t.Errorf("expected pattern-engine, got %q", a.Provider)
	}
}

func TestAnalyze_CacheHit(t *testing.T) {
	t.Parallel()
	e := NewEngine(Config{CacheTTL: time.Hour})
	actx := AnalysisContext{IncidentID: "cache-int"}

	first, _ := e.Analyze(context.Background(), actx)
	if first.Cached {
		t.Error("first should not be cached")
	}
	second, _ := e.Analyze(context.Background(), actx)
	if !second.Cached {
		t.Error("second should be cached")
	}
}

// --- LLM integration via mock server ---

func TestLLMAnalyze_OpenAI_Success(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"content": `{"root_cause":"test root cause","confidence":0.8}`}},
			},
		})
	}))
	defer srv.Close()

	e := NewEngine(Config{Provider: ProviderOpenAI, APIKey: "k", BaseURL: srv.URL, Timeout: 5 * time.Second, CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "llm-oa"}
	a, err := e.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if a.RootCause != "test root cause" {
		t.Errorf("expected 'test root cause', got %q", a.RootCause)
	}
	if a.Provider != "openai" {
		t.Errorf("expected openai provider, got %q", a.Provider)
	}
}

func TestLLMAnalyze_Anthropic_Success(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"content": []map[string]string{{"text": `{"root_cause":"anthropic cause"}`}},
		})
	}))
	defer srv.Close()

	e := NewEngine(Config{Provider: ProviderAnthropic, APIKey: "k", BaseURL: srv.URL, Timeout: 5 * time.Second, CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "llm-an"}
	a, err := e.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if a.RootCause != "anthropic cause" {
		t.Errorf("expected 'anthropic cause', got %q", a.RootCause)
	}
}

func TestLLMAnalyze_FallsBackOnHTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	e := NewEngine(Config{Provider: ProviderOpenAI, APIKey: "k", BaseURL: srv.URL, Timeout: 5 * time.Second, CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "llm-err"}
	a, err := e.Analyze(context.Background(), actx)
	if err != nil {
		t.Fatalf("should not error, should fall back: %v", err)
	}
	if a.Provider != "pattern-engine" {
		t.Errorf("expected fallback to pattern-engine, got %q", a.Provider)
	}
}

// --- truncate internal tests ---

func TestTruncate_PreservesShort(t *testing.T) {
	t.Parallel()
	if truncate("ab", 5) != "ab" {
		t.Error("should preserve short string")
	}
}

func TestTruncate_CutsLong(t *testing.T) {
	t.Parallel()
	if truncate("abcdef", 3) != "abc" {
		t.Error("should cut to 3 chars")
	}
}
