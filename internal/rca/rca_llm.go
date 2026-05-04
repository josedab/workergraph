// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rca

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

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

func buildPrompt(actx AnalysisContext) string {
	var sb strings.Builder
	sb.WriteString("You are an expert in distributed systems and background job queue infrastructure. Analyze this incident and provide root cause analysis.\n\n")
	sb.WriteString("## Incident Details\n")
	sb.WriteString(fmt.Sprintf("- ID: %s\n- Type: %s\n- Severity: %s\n", actx.IncidentID, actx.IncidentType, actx.Severity))
	sb.WriteString(fmt.Sprintf("- Affected Queues: %s\n- First Seen: %s\n", strings.Join(actx.AffectedQueues, ", "), actx.FirstSeenAt.Format(time.RFC3339)))
	if actx.Environment != "" {
		sb.WriteString(fmt.Sprintf("- Environment: %s\n", actx.Environment))
	}
	sb.WriteString("\n")

	if len(actx.Signals) > 0 {
		sb.WriteString("## Correlated Signals\n")
		for i, s := range actx.Signals {
			sb.WriteString(fmt.Sprintf("%d. [%s] %s - %s\n", i+1, s.Type, s.Source, s.Summary))
		}
		sb.WriteString("\n")
	}

	if actx.HistoricalCount > 0 {
		sb.WriteString(fmt.Sprintf("## Historical Context\n%d similar incidents have been resolved previously. Consider recurring patterns.\n\n", actx.HistoricalCount))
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
