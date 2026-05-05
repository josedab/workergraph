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

// --- llmAnalyze tests ---

func TestLLMAnalyze_EmptyAPIKey(t *testing.T) {
	t.Parallel()
	e := NewEngine(Config{Provider: ProviderOpenAI, APIKey: "", CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "inc-empty-key"}
	_, err := e.llmAnalyze(context.Background(), actx)
	if err == nil {
		t.Error("expected error for empty API key")
	}
	if !strings.Contains(err.Error(), "no API key") {
		t.Errorf("expected 'no API key' error, got %q", err.Error())
	}
}

func TestLLMAnalyze_UnsupportedProvider(t *testing.T) {
	t.Parallel()
	e := NewEngine(Config{Provider: "unknown-provider", APIKey: "test-key", CacheTTL: time.Minute})
	actx := AnalysisContext{IncidentID: "inc-unsupported"}
	_, err := e.llmAnalyze(context.Background(), actx)
	if err == nil {
		t.Error("expected error for unsupported provider")
	}
	if !strings.Contains(err.Error(), "unsupported provider") {
		t.Errorf("expected 'unsupported provider' error, got %q", err.Error())
	}
}

// --- callOpenAI tests ---

func TestCallOpenAI_AuthorizationHeader(t *testing.T) {
	t.Parallel()
	var capturedAuth string
	var capturedModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		capturedModel, _ = body["model"].(string)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"content": `{"root_cause":"test"}`}},
			},
		})
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   "sk-test-key-123",
		Model:    "gpt-4",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callOpenAI(context.Background(), "test prompt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedAuth != "Bearer sk-test-key-123" {
		t.Errorf("expected Authorization header 'Bearer sk-test-key-123', got %q", capturedAuth)
	}
	if capturedModel != "gpt-4" {
		t.Errorf("expected model gpt-4, got %q", capturedModel)
	}
}

func TestCallOpenAI_APITimeout(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		json.NewEncoder(w).Encode(map[string]interface{}{"choices": []interface{}{}})
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Timeout:  100 * time.Millisecond,
		CacheTTL: time.Minute,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := e.callOpenAI(ctx, "test prompt")
	if err == nil {
		t.Error("expected timeout error")
	}
}

func TestCallOpenAI_MalformedJSONResponse(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("not json at all"))
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callOpenAI(context.Background(), "test prompt")
	if err == nil {
		t.Error("expected error for malformed JSON")
	}
}

func TestCallOpenAI_NoChoicesReturned(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"choices": []interface{}{}})
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callOpenAI(context.Background(), "test prompt")
	if err == nil {
		t.Error("expected error for empty choices")
	}
}

func TestCallOpenAI_NonOKStatus(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callOpenAI(context.Background(), "test prompt")
	if err == nil {
		t.Error("expected error for non-200 status")
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("expected status 429 in error, got %q", err.Error())
	}
}

// --- API key leak prevention ---

func TestCallOpenAI_APIKeyNotInError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal error"}`))
	}))
	defer srv.Close()

	apiKey := "sk-super-secret-key-12345"
	e := NewEngine(Config{
		Provider: ProviderOpenAI,
		APIKey:   apiKey,
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callOpenAI(context.Background(), "test prompt")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), apiKey) {
		t.Error("API key leaked in error message")
	}
}

// --- buildPrompt tests ---

func TestBuildPrompt_IncludesIncidentDetails(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID:    "inc-123",
		IncidentType:  "backlog_growth",
		Severity:      "critical",
		Environment:   "production",
		AffectedQueues: []string{"q1", "q2"},
		FirstSeenAt:   time.Now(),
	}

	prompt := buildPrompt(actx)
	if !strings.Contains(prompt, "inc-123") {
		t.Error("expected incident ID in prompt")
	}
	if !strings.Contains(prompt, "backlog_growth") {
		t.Error("expected incident type in prompt")
	}
	if !strings.Contains(prompt, "critical") {
		t.Error("expected severity in prompt")
	}
	if !strings.Contains(prompt, "production") {
		t.Error("expected environment in prompt")
	}
	if !strings.Contains(prompt, "q1") || !strings.Contains(prompt, "q2") {
		t.Error("expected affected queues in prompt")
	}
}

func TestBuildPrompt_IncludesSignals(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID: "inc-1",
		Signals: []Signal{
			{Type: "metric", Source: "prometheus", Summary: "CPU spike"},
			{Type: "log", Source: "app", Summary: "OOM killed"},
		},
	}

	prompt := buildPrompt(actx)
	if !strings.Contains(prompt, "CPU spike") {
		t.Error("expected signal summary in prompt")
	}
	if !strings.Contains(prompt, "Correlated Signals") {
		t.Error("expected Correlated Signals section")
	}
}

func TestBuildPrompt_IncludesHistoricalContext(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID:      "inc-1",
		HistoricalCount: 5,
	}

	prompt := buildPrompt(actx)
	if !strings.Contains(prompt, "5 similar incidents") {
		t.Error("expected historical count in prompt")
	}
}

func TestBuildPrompt_NoSignals_SkipsSignalSection(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID: "inc-1",
		Signals:    nil,
	}

	prompt := buildPrompt(actx)
	if strings.Contains(prompt, "Correlated Signals") {
		t.Error("expected no Correlated Signals section when empty")
	}
}

func TestBuildPrompt_NoEnvironment_SkipsEnv(t *testing.T) {
	t.Parallel()
	actx := AnalysisContext{
		IncidentID:  "inc-1",
		Environment: "",
	}

	prompt := buildPrompt(actx)
	if strings.Contains(prompt, "Environment:") {
		t.Error("expected no Environment line when empty")
	}
}

// --- parseLLMResponse edge cases ---

func TestParseLLMResponse_ValidJSON(t *testing.T) {
	t.Parallel()
	a := parseLLMResponse(`{"root_cause":"deploy bug","explanation":"deploy broke it","confidence":0.85}`)
	if a.RootCause != "deploy bug" {
		t.Errorf("expected deploy bug, got %q", a.RootCause)
	}
	if a.Confidence != 0.85 {
		t.Errorf("expected 0.85, got %f", a.Confidence)
	}
}

func TestParseLLMResponse_MalformedJSON(t *testing.T) {
	t.Parallel()
	a := parseLLMResponse("this is not json at all")
	if a.RootCause != "LLM analysis" {
		t.Errorf("expected fallback root cause, got %q", a.RootCause)
	}
	if a.Confidence != 0.5 {
		t.Errorf("expected fallback confidence 0.5, got %f", a.Confidence)
	}
}

func TestParseLLMResponse_MarkdownCodeFences(t *testing.T) {
	t.Parallel()
	content := "```json\n{\"root_cause\":\"fenced\"}\n```"
	a := parseLLMResponse(content)
	if a.RootCause != "fenced" {
		t.Errorf("expected 'fenced', got %q", a.RootCause)
	}
}

// --- callAnthropic tests ---

func TestCallAnthropic_NoContentReturned(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{"content": []interface{}{}})
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderAnthropic,
		APIKey:   "test-key",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callAnthropic(context.Background(), "test prompt")
	if err == nil {
		t.Error("expected error for empty content")
	}
}

func TestCallAnthropic_HeadersSet(t *testing.T) {
	t.Parallel()
	var capturedAPIKey string
	var capturedVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAPIKey = r.Header.Get("x-api-key")
		capturedVersion = r.Header.Get("anthropic-version")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"content": []map[string]string{{"text": `{"root_cause":"test"}`}},
		})
	}))
	defer srv.Close()

	e := NewEngine(Config{
		Provider: ProviderAnthropic,
		APIKey:   "ant-key-123",
		BaseURL:  srv.URL,
		Timeout:  5 * time.Second,
		CacheTTL: time.Minute,
	})

	_, err := e.callAnthropic(context.Background(), "test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedAPIKey != "ant-key-123" {
		t.Errorf("expected x-api-key ant-key-123, got %q", capturedAPIKey)
	}
	if capturedVersion != "2023-06-01" {
		t.Errorf("expected anthropic-version 2023-06-01, got %q", capturedVersion)
	}
}
