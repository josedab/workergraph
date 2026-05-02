// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// LLMProvider defines the interface for LLM-backed query expansion.
type LLMProvider interface {
	ExpandQuery(ctx context.Context, query string, systemState *SystemState) (*ExpandedQuery, error)
	GenerateInvestigation(ctx context.Context, incident IncidentContext) (string, error)
}

// SystemState provides current system context for LLM-aware suggestions.
type SystemState struct {
	DegradedQueues  int       `json:"degraded_queues"`
	StalledQueues   int       `json:"stalled_queues"`
	ActiveIncidents int       `json:"active_incidents"`
	OfflineWorkers  int       `json:"offline_workers"`
	TopRiskQueues   []string  `json:"top_risk_queues"`
	RecentEvents    []string  `json:"recent_events"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// ExpandedQuery is the result of LLM-powered query expansion.
type ExpandedQuery struct {
	OriginalQuery  string            `json:"original_query"`
	Intent         string            `json:"intent"`
	StructuredQuery StructuredQuery  `json:"structured_query"`
	Confidence     float64           `json:"confidence"`
	Explanation    string            `json:"explanation"`
	Suggestions    []string          `json:"suggestions,omitempty"`
}

// StructuredQuery represents a validated, structured WorkerGraph query.
type StructuredQuery struct {
	Entity      string            `json:"entity"` // "queue", "incident", "worker", "job"
	Action      string            `json:"action"` // "list", "get", "count", "compare"
	Filters     map[string]string `json:"filters,omitempty"`
	TimeRange   string            `json:"time_range,omitempty"`
	Limit       int               `json:"limit,omitempty"`
	SortBy      string            `json:"sort_by,omitempty"`
}

// IncidentContext provides context for conversational incident investigation.
type IncidentContext struct {
	IncidentID    string            `json:"incident_id"`
	IncidentType  string            `json:"incident_type"`
	Severity      string            `json:"severity"`
	AffectedQueues []string         `json:"affected_queues"`
	Findings      []string          `json:"findings"`
	Timeline      []string          `json:"timeline"`
	RelatedDeploys []string         `json:"related_deploys"`
}

// NLOpsEngine enhances the existing pattern-matching parser with LLM-powered
// query expansion, context-aware suggestions, and conversational flows.
type NLOpsEngine struct {
	parser       *Parser
	llm          LLMProvider
	mu           sync.RWMutex
	systemState  *SystemState
	conversations map[string]*Conversation
}

// Conversation tracks a multi-turn conversational investigation.
type Conversation struct {
	ID        string       `json:"id"`
	UserID    string       `json:"user_id"`
	Channel   string       `json:"channel"` // "slack", "teams", "cli"
	Messages  []Message    `json:"messages"`
	Context   *IncidentContext `json:"context,omitempty"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// Message represents a single message in a conversation.
type Message struct {
	Role      string    `json:"role"` // "user", "assistant"
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// NewNLOpsEngine creates an NLOps engine with optional LLM provider.
func NewNLOpsEngine(parser *Parser, llm LLMProvider) *NLOpsEngine {
	return &NLOpsEngine{
		parser:        parser,
		llm:           llm,
		systemState:   &SystemState{},
		conversations: make(map[string]*Conversation),
	}
}

// ProcessQuery handles a natural language query with LLM fallback.
func (e *NLOpsEngine) ProcessQuery(ctx context.Context, query string) (*QueryResult, error) {
	// First try the pattern-matching parser
	result, err := e.parser.Parse(ctx, query)
	if err != nil {
		return nil, err
	}

	// If confidence is high enough, return the pattern-matched result
	if result.Confidence >= 0.5 {
		// Enhance with context-aware suggestions
		result.Data = e.addContextSuggestions(result)
		return result, nil
	}

	// Fall back to LLM-powered expansion if available
	if e.llm != nil {
		expanded, err := e.llm.ExpandQuery(ctx, query, e.getSystemState())
		if err != nil {
			slog.Warn("nlops: LLM expansion failed, using pattern match", "error", err)
			return result, nil
		}

		// Convert expanded query to a QueryResult
		return &QueryResult{
			Query:      query,
			Intent:     expanded.Intent,
			Confidence: expanded.Confidence,
			Data:       expanded.StructuredQuery,
			Summary:    expanded.Explanation,
			ParsedAt:   time.Now().UTC(),
		}, nil
	}

	return result, nil
}

// ContextAwareSuggestions returns suggestions based on current system state.
func (e *NLOpsEngine) ContextAwareSuggestions() []string {
	state := e.getSystemState()
	var suggestions []string

	if state.DegradedQueues > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("Show me the %d degraded queues", state.DegradedQueues),
			"Why are queues degraded?",
		)
	}
	if state.ActiveIncidents > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("Summarize %d active incidents", state.ActiveIncidents),
			"What's the most critical incident?",
		)
	}
	if state.OfflineWorkers > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("Why are %d workers offline?", state.OfflineWorkers),
			"Show offline worker details",
		)
	}
	if len(state.TopRiskQueues) > 0 {
		suggestions = append(suggestions,
			fmt.Sprintf("What's wrong with %s?", state.TopRiskQueues[0]),
		)
	}

	if len(suggestions) == 0 {
		suggestions = append(suggestions,
			"System summary",
			"Show all queues",
			"Any incidents?",
		)
	}

	return suggestions
}

// StartConversation begins a conversational investigation flow.
func (e *NLOpsEngine) StartConversation(userID, channel string) *Conversation {
	e.mu.Lock()
	defer e.mu.Unlock()

	conv := &Conversation{
		ID:        fmt.Sprintf("conv-%s-%d", userID, time.Now().UnixNano()%100000),
		UserID:    userID,
		Channel:   channel,
		Messages:  []Message{},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	e.conversations[conv.ID] = conv
	return conv
}

// ContinueConversation adds a message and generates a response.
func (e *NLOpsEngine) ContinueConversation(ctx context.Context, convID, userMessage string) (*Message, error) {
	e.mu.Lock()
	conv, ok := e.conversations[convID]
	if !ok {
		e.mu.Unlock()
		return nil, fmt.Errorf("nlops: conversation %s not found", convID)
	}

	conv.Messages = append(conv.Messages, Message{
		Role:      "user",
		Content:   userMessage,
		Timestamp: time.Now().UTC(),
	})
	conv.UpdatedAt = time.Now().UTC()
	e.mu.Unlock()

	// Process the query
	result, err := e.ProcessQuery(ctx, userMessage)
	if err != nil {
		return nil, err
	}

	response := &Message{
		Role:      "assistant",
		Content:   result.Summary,
		Timestamp: time.Now().UTC(),
	}

	e.mu.Lock()
	conv.Messages = append(conv.Messages, *response)
	e.mu.Unlock()

	return response, nil
}

// GetConversation returns a conversation by ID.
func (e *NLOpsEngine) GetConversation(convID string) (*Conversation, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	conv, ok := e.conversations[convID]
	if !ok {
		return nil, false
	}
	return conv, true
}

// UpdateSystemState updates the current system state for context-aware suggestions.
func (e *NLOpsEngine) UpdateSystemState(state SystemState) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state.UpdatedAt = time.Now().UTC()
	e.systemState = &state
}

func (e *NLOpsEngine) getSystemState() *SystemState {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.systemState
}

func (e *NLOpsEngine) addContextSuggestions(result *QueryResult) interface{} {
	state := e.getSystemState()
	if state == nil {
		return result.Data
	}

	// Wrap data with follow-up suggestions
	type enrichedData struct {
		Data        interface{} `json:"data"`
		FollowUps   []string    `json:"follow_up_suggestions,omitempty"`
	}

	var followUps []string
	switch result.Intent {
	case "list_degraded_queues":
		followUps = []string{"Why is this queue degraded?", "Show retry rate trends", "Any related incidents?"}
	case "list_incidents":
		followUps = []string{"Investigate the most critical one", "Show affected queues", "What changed recently?"}
	case "worker_status":
		followUps = []string{"Show worker pool details", "When did workers go offline?", "Are queues affected?"}
	case "system_summary":
		followUps = []string{"Drill into degraded queues", "Show recent incidents", "Capacity overview"}
	}

	if len(followUps) > 0 {
		return enrichedData{Data: result.Data, FollowUps: followUps}
	}
	return result.Data
}

// ValidateStructuredQuery checks that a structured query is safe to execute.
func ValidateStructuredQuery(sq StructuredQuery) error {
	validEntities := map[string]bool{"queue": true, "incident": true, "worker": true, "job": true, "deployment": true, "slo": true}
	if !validEntities[sq.Entity] {
		return fmt.Errorf("nlops: invalid entity %q", sq.Entity)
	}

	validActions := map[string]bool{"list": true, "get": true, "count": true, "compare": true}
	if !validActions[sq.Action] {
		return fmt.Errorf("nlops: invalid action %q", sq.Action)
	}

	if sq.Limit > 1000 {
		return fmt.Errorf("nlops: limit %d exceeds maximum of 1000", sq.Limit)
	}

	// Reject any filter keys that could be injection vectors
	for key := range sq.Filters {
		if strings.ContainsAny(key, "';\"\\") {
			return fmt.Errorf("nlops: invalid filter key %q", key)
		}
	}

	return nil
}

// SlackBotConfig configures the Slack bot integration.
type SlackBotConfig struct {
	Enabled        bool   `json:"enabled" yaml:"enabled"`
	Token          string `json:"token" yaml:"token"`
	SigningSecret  string `json:"signing_secret" yaml:"signing_secret"`
	AppID          string `json:"app_id" yaml:"app_id"`
	DefaultChannel string `json:"default_channel" yaml:"default_channel"`
}

// TeamsBotConfig configures the Microsoft Teams bot integration.
type TeamsBotConfig struct {
	Enabled  bool   `json:"enabled" yaml:"enabled"`
	AppID    string `json:"app_id" yaml:"app_id"`
	Password string `json:"password" yaml:"password"`
}

// BotMessage represents a message to/from a chat bot.
type BotMessage struct {
	Channel   string    `json:"channel"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	ThreadTS  string    `json:"thread_ts,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// BotResponse represents the bot's response to a user message.
type BotResponse struct {
	Text        string   `json:"text"`
	Blocks      []Block  `json:"blocks,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
	ThreadTS    string   `json:"thread_ts,omitempty"`
}

// Block represents a Slack Block Kit block for rich message formatting.
type Block struct {
	Type string `json:"type"`
	Text *BlockText `json:"text,omitempty"`
}

// BlockText represents text within a Block.
type BlockText struct {
	Type string `json:"type"` // "mrkdwn", "plain_text"
	Text string `json:"text"`
}

// ProcessBotMessage handles an incoming bot message and returns a response.
func (e *NLOpsEngine) ProcessBotMessage(ctx context.Context, msg BotMessage) (*BotResponse, error) {
	result, err := e.ProcessQuery(ctx, msg.Text)
	if err != nil {
		return &BotResponse{
			Text: fmt.Sprintf("Sorry, I encountered an error: %v", err),
		}, nil
	}

	response := &BotResponse{
		Text:        result.Summary,
		Suggestions: e.ContextAwareSuggestions(),
		ThreadTS:    msg.ThreadTS,
	}

	// Add rich formatting for Slack
	if result.Intent != "unknown" {
		response.Blocks = []Block{
			{Type: "section", Text: &BlockText{Type: "mrkdwn", Text: fmt.Sprintf("*%s*\n%s", result.Intent, result.Summary)}},
		}
	}

	return response, nil
}
