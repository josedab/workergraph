// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package rca provides intelligent root cause analysis powered by LLM integration
// and structured signal correlation.
package rca

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// Provider specifies the LLM provider to use.
type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
)

// Config configures the RCA engine.
type Config struct {
	Provider  Provider      `yaml:"provider" json:"provider"`
	APIKey    string        `yaml:"api_key" json:"-"`
	Model     string        `yaml:"model" json:"model"`
	BaseURL   string        `yaml:"base_url" json:"base_url,omitempty"`
	Timeout   time.Duration `yaml:"timeout" json:"timeout"`
	MaxTokens int           `yaml:"max_tokens" json:"max_tokens"`
	CacheTTL  time.Duration `yaml:"cache_ttl" json:"cache_ttl"`
}

// DefaultConfig returns sensible defaults for the RCA engine.
func DefaultConfig() Config {
	return Config{
		Provider:  ProviderOpenAI,
		Model:     "gpt-4o",
		Timeout:   30 * time.Second,
		MaxTokens: 2000,
		CacheTTL:  15 * time.Minute,
	}
}

// Signal represents a correlated event used as RCA input.
type Signal struct {
	Type      string                 `json:"type"`
	Source    string                 `json:"source"`
	Timestamp time.Time             `json:"timestamp"`
	Summary   string                `json:"summary"`
	Severity  string                `json:"severity,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// AnalysisContext is the structured input assembled from correlated signals.
type AnalysisContext struct {
	IncidentID      string    `json:"incident_id"`
	IncidentType    string    `json:"incident_type"`
	Severity        string    `json:"severity"`
	AffectedQueues  []string  `json:"affected_queues"`
	FirstSeenAt     time.Time `json:"first_seen_at"`
	Signals         []Signal  `json:"signals"`
	HistoricalCount int       `json:"historical_similar_count"`
	Environment     string    `json:"environment"`
}

// Analysis is the output of root cause analysis.
type Analysis struct {
	IncidentID       string         `json:"incident_id"`
	RootCause        string         `json:"root_cause"`
	Explanation      string         `json:"explanation"`
	Confidence       float64        `json:"confidence"`
	Evidence         []EvidenceItem `json:"evidence"`
	Recommendations  []string       `json:"recommendations"`
	SimilarIncidents []string       `json:"similar_incidents,omitempty"`
	GeneratedAt      time.Time      `json:"generated_at"`
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	Cached           bool           `json:"cached"`
}

// EvidenceItem links a claim to supporting data.
type EvidenceItem struct {
	Claim      string  `json:"claim"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
}

// KnownPattern is a historical incident pattern for confidence scoring.
type KnownPattern struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Indicators  []string `json:"indicators"`
	Resolution  string   `json:"resolution"`
	Occurrences int      `json:"occurrences"`
}

// Engine performs root cause analysis using LLM integration and pattern matching.
type Engine struct {
	cfg      Config
	client   *http.Client
	patterns []KnownPattern
	cache    map[string]*cachedAnalysis
	mu       sync.RWMutex
}

type cachedAnalysis struct {
	analysis  *Analysis
	expiresAt time.Time
}

// NewEngine creates a new RCA engine.
func NewEngine(cfg Config) *Engine {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = 15 * time.Minute
	}
	return &Engine{
		cfg:      cfg,
		client:   &http.Client{Timeout: cfg.Timeout},
		patterns: defaultPatterns(),
		cache:    make(map[string]*cachedAnalysis),
	}
}

// AddPattern registers a known incident pattern for confidence scoring.
func (e *Engine) AddPattern(p KnownPattern) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.patterns = append(e.patterns, p)
}

// Analyze performs root cause analysis on an incident.
func (e *Engine) Analyze(ctx context.Context, actx AnalysisContext) (*Analysis, error) {
	e.mu.RLock()
	if cached, ok := e.cache[actx.IncidentID]; ok && time.Now().Before(cached.expiresAt) {
		e.mu.RUnlock()
		result := *cached.analysis
		result.Cached = true
		return &result, nil
	}
	e.mu.RUnlock()

	analysis, err := e.llmAnalyze(ctx, actx)
	if err != nil {
		analysis = e.patternAnalyze(actx)
	}

	analysis = e.scoreConfidence(analysis, actx)

	e.mu.Lock()
	e.cache[actx.IncidentID] = &cachedAnalysis{
		analysis:  analysis,
		expiresAt: time.Now().Add(e.cfg.CacheTTL),
	}
	e.mu.Unlock()

	return analysis, nil
}

// AssembleContext builds an AnalysisContext from incident and related data.
func AssembleContext(
	incident domain.Incident,
	deployments []domain.Deployment,
	dependencies []domain.Dependency,
	recentIncidents []domain.Incident,
) AnalysisContext {
	ctx := AnalysisContext{
		IncidentID:      incident.ID,
		IncidentType:    string(incident.IncType),
		Severity:        string(incident.Severity),
		AffectedQueues:  incident.QueueIDs,
		FirstSeenAt:     incident.FirstSeenAt,
		HistoricalCount: len(recentIncidents),
	}

	for _, d := range deployments {
		if d.DeployedAt.After(incident.FirstSeenAt.Add(-1*time.Hour)) &&
			d.DeployedAt.Before(incident.FirstSeenAt.Add(15*time.Minute)) {
			ctx.Signals = append(ctx.Signals, Signal{
				Type:      "deploy",
				Source:    d.Service,
				Timestamp: d.DeployedAt,
				Summary:   fmt.Sprintf("Deployment of %s (SHA: %s) to %s", d.Service, truncate(d.SHA, 8), d.Environment),
				Metadata:  map[string]interface{}{"sha": d.SHA, "environment": d.Environment},
			})
		}
	}

	for _, dep := range dependencies {
		if dep.HealthStatus != "healthy" || dep.ErrorRate > 0.05 {
			ctx.Signals = append(ctx.Signals, Signal{
				Type:     "dependency_change",
				Source:   dep.Name,
				Summary:  fmt.Sprintf("Dependency %s (%s) health: %s, error rate: %.1f%%", dep.Name, dep.DepType, dep.HealthStatus, dep.ErrorRate*100),
				Severity: dependencySeverity(dep.ErrorRate),
			})
		}
	}

	for _, f := range incident.Findings {
		ctx.Signals = append(ctx.Signals, Signal{
			Type:    "incident",
			Source:  incident.ID,
			Summary: f.Summary,
		})
	}

	sort.Slice(ctx.Signals, func(i, j int) bool {
		return ctx.Signals[i].Timestamp.Before(ctx.Signals[j].Timestamp)
	})

	return ctx
}

func (e *Engine) llmAnalyze(ctx context.Context, actx AnalysisContext) (*Analysis, error) {
	if e.cfg.APIKey == "" {
		return nil, fmt.Errorf("rca: no API key configured")
	}

	prompt := buildPrompt(actx)

	var result *Analysis
	var err error
	switch e.cfg.Provider {
	case ProviderOpenAI:
		result, err = e.callOpenAI(ctx, prompt)
	case ProviderAnthropic:
		result, err = e.callAnthropic(ctx, prompt)
	default:
		return nil, fmt.Errorf("rca: unsupported provider %q", e.cfg.Provider)
	}
	if err != nil {
		return nil, err
	}

	result.IncidentID = actx.IncidentID
	result.Provider = string(e.cfg.Provider)
	result.Model = e.cfg.Model
	result.GeneratedAt = time.Now().UTC()
	return result, nil
}

func (e *Engine) callOpenAI(ctx context.Context, prompt string) (*Analysis, error) {
	baseURL := e.cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model":       e.cfg.Model,
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens":  e.cfg.MaxTokens,
		"temperature": 0.2,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("rca openai: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.cfg.APIKey)

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rca openai: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("rca openai: status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("rca openai: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("rca openai: no choices returned")
	}

	return parseLLMResponse(result.Choices[0].Message.Content), nil
}

func (e *Engine) callAnthropic(ctx context.Context, prompt string) (*Analysis, error) {
	baseURL := e.cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model":      e.cfg.Model,
		"max_tokens": e.cfg.MaxTokens,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("rca anthropic: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", e.cfg.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("rca anthropic: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("rca anthropic: status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("rca anthropic: %w", err)
	}
	if len(result.Content) == 0 {
		return nil, fmt.Errorf("rca anthropic: no content returned")
	}

	return parseLLMResponse(result.Content[0].Text), nil
}

func (e *Engine) patternAnalyze(actx AnalysisContext) *Analysis {
	analysis := &Analysis{
		IncidentID:  actx.IncidentID,
		Provider:    "pattern-engine",
		Model:       "rule-based",
		GeneratedAt: time.Now().UTC(),
	}

	e.mu.RLock()
	patterns := e.patterns
	e.mu.RUnlock()

	signalSummaries := make([]string, len(actx.Signals))
	for i, s := range actx.Signals {
		signalSummaries[i] = s.Summary
	}
	allText := strings.Join(signalSummaries, " ") + " " + actx.IncidentType

	var bestMatch *KnownPattern
	bestScore := 0.0
	for i, p := range patterns {
		score := patternMatchScore(allText, p.Indicators)
		if score > bestScore {
			bestScore = score
			bestMatch = &patterns[i]
		}
	}

	if bestMatch != nil && bestScore > 0.3 {
		analysis.RootCause = bestMatch.Description
		analysis.Explanation = fmt.Sprintf("Pattern match: %s (%.0f%% confidence). %s", bestMatch.Type, bestScore*100, bestMatch.Resolution)
		analysis.Confidence = bestScore
		analysis.Recommendations = []string{bestMatch.Resolution}
		analysis.Evidence = []EvidenceItem{{Claim: bestMatch.Description, Source: "pattern-engine", Confidence: bestScore}}
	} else {
		analysis.RootCause = "Unknown - insufficient signal correlation"
		analysis.Explanation = fmt.Sprintf("No strong pattern match found for %s incident. Manual investigation recommended.", actx.IncidentType)
		analysis.Confidence = 0.2
		analysis.Recommendations = []string{
			"Review recent deployments for configuration changes",
			"Check dependency health dashboards",
			"Inspect worker logs for error patterns",
		}
	}

	for _, s := range actx.Signals {
		if s.Type == "deploy" || s.Type == "dependency_change" {
			conf := 0.6
			if s.Type == "dependency_change" {
				conf = 0.7
			}
			analysis.Evidence = append(analysis.Evidence, EvidenceItem{
				Claim: fmt.Sprintf("%s: %s", s.Type, s.Summary), Source: s.Source, Confidence: conf,
			})
		}
	}

	return analysis
}

func (e *Engine) scoreConfidence(analysis *Analysis, actx AnalysisContext) *Analysis {
	e.mu.RLock()
	patterns := e.patterns
	e.mu.RUnlock()

	adjusted := analysis.Confidence
	for _, p := range patterns {
		if patternMatchScore(analysis.RootCause, p.Indicators) > 0.5 {
			adjusted = math.Min(0.99, adjusted+0.15)
			break
		}
	}
	if len(actx.Signals) >= 3 {
		adjusted = math.Min(0.99, adjusted+0.1)
	}
	if len(actx.Signals) == 0 {
		adjusted *= 0.5
	}
	analysis.Confidence = math.Round(adjusted*100) / 100
	return analysis
}

func buildPrompt(actx AnalysisContext) string {
	var sb strings.Builder
	sb.WriteString("You are an expert in distributed systems and background job queue infrastructure. Analyze this incident and provide root cause analysis.\n\n")
	sb.WriteString("## Incident Details\n")
	sb.WriteString(fmt.Sprintf("- ID: %s\n- Type: %s\n- Severity: %s\n", actx.IncidentID, actx.IncidentType, actx.Severity))
	sb.WriteString(fmt.Sprintf("- Affected Queues: %s\n- First Seen: %s\n\n", strings.Join(actx.AffectedQueues, ", "), actx.FirstSeenAt.Format(time.RFC3339)))

	if len(actx.Signals) > 0 {
		sb.WriteString("## Correlated Signals\n")
		for i, s := range actx.Signals {
			sb.WriteString(fmt.Sprintf("%d. [%s] %s - %s\n", i+1, s.Type, s.Source, s.Summary))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Response Format (JSON)\n")
	sb.WriteString(`{"root_cause":"...","explanation":"...","confidence":0.85,"evidence":[{"claim":"...","source":"...","confidence":0.9}],"recommendations":["..."]}`)
	sb.WriteString("\n\nRespond ONLY with the JSON object.")
	return sb.String()
}

func parseLLMResponse(content string) *Analysis {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	analysis := &Analysis{}
	if err := json.Unmarshal([]byte(content), analysis); err != nil {
		analysis.RootCause = "LLM analysis"
		analysis.Explanation = content
		analysis.Confidence = 0.5
	}
	return analysis
}

func patternMatchScore(text string, indicators []string) float64 {
	if len(indicators) == 0 {
		return 0
	}
	lower := strings.ToLower(text)
	matches := 0
	for _, ind := range indicators {
		if strings.Contains(lower, strings.ToLower(ind)) {
			matches++
		}
	}
	return float64(matches) / float64(len(indicators))
}

func dependencySeverity(errorRate float64) string {
	switch {
	case errorRate > 0.5:
		return "critical"
	case errorRate > 0.2:
		return "high"
	case errorRate > 0.05:
		return "medium"
	default:
		return "low"
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func defaultPatterns() []KnownPattern {
	return []KnownPattern{
		{ID: "deploy-regression", Type: "deployment", Description: "Recent deployment caused regression in job processing", Indicators: []string{"deploy", "regression", "error rate", "failure", "rollback"}, Resolution: "Consider rolling back the most recent deployment."},
		{ID: "upstream-dependency-failure", Type: "dependency", Description: "Upstream dependency failure causing job failures", Indicators: []string{"timeout", "connection refused", "dependency", "upstream", "503"}, Resolution: "Check dependency health. Consider circuit breaking or retry with backoff."},
		{ID: "resource-exhaustion", Type: "capacity", Description: "Worker pool resource exhaustion from backlog growth", Indicators: []string{"backlog", "memory", "cpu", "exhaustion", "oom", "capacity", "stalled"}, Resolution: "Scale worker pool. Check for memory leaks in job handlers."},
		{ID: "retry-storm", Type: "retry_storm", Description: "Retry storm amplifying transient failures", Indicators: []string{"retry", "storm", "exponential", "retry_count", "max retries"}, Resolution: "Implement exponential backoff with jitter. Consider dead-lettering."},
		{ID: "redis-connectivity", Type: "infrastructure", Description: "Redis connectivity issues causing queue disruption", Indicators: []string{"redis", "connection", "ECONNREFUSED", "ping failed", "cluster"}, Resolution: "Check Redis cluster health and sentinel failover status."},
		{ID: "schema-migration", Type: "deployment", Description: "Database schema migration causing job processing errors", Indicators: []string{"migration", "schema", "column", "table", "database"}, Resolution: "Review migration compatibility with running workers."},
	}
}
