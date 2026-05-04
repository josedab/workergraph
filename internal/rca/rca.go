// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package rca provides intelligent root cause analysis powered by LLM integration
// and structured signal correlation.
package rca

import (
	"context"
	"fmt"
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
	cfg       Config
	client    *http.Client
	patterns  []KnownPattern
	cache     map[string]*cachedAnalysis
	mu        sync.RWMutex
	feedback  *FeedbackStore
	rag       *RAGPipeline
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
		feedback: NewFeedbackStore(),
		rag:      NewRAGPipeline(DefaultRAGConfig()),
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

	// Retrieve similar past incidents via RAG
	similar := e.rag.Retrieve(actx)
	if len(similar) > 0 {
		ids := make([]string, len(similar))
		for i, s := range similar {
			ids[i] = s.IncidentID
		}
		actx.HistoricalCount = len(similar)
	}

	analysis, err := e.llmAnalyze(ctx, actx)
	if err != nil {
		analysis = e.patternAnalyze(actx)
	}

	// Enrich with similar incidents
	if len(similar) > 0 {
		for _, s := range similar {
			analysis.SimilarIncidents = append(analysis.SimilarIncidents, s.IncidentID)
		}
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

// FeedbackStore returns the engine's feedback store.
func (e *Engine) FeedbackStore() *FeedbackStore { return e.feedback }

// RAGPipeline returns the engine's RAG pipeline.
func (e *Engine) RAGPipeline() *RAGPipeline { return e.rag }

// SubmitFeedback records operator feedback and indexes the resolved incident.
func (e *Engine) SubmitFeedback(fb Feedback) {
	e.feedback.Submit(fb)

	// If we have an analysis cached, index it for RAG retrieval
	e.mu.RLock()
	cached, ok := e.cache[fb.IncidentID]
	e.mu.RUnlock()

	if ok && cached.analysis != nil {
		resolution := fb.ActualCause
		if resolution == "" {
			resolution = cached.analysis.RootCause
		}
		e.rag.Index(fb.IncidentID, cached.analysis.IncidentID, cached.analysis.RootCause, resolution, &fb)
	}
}
