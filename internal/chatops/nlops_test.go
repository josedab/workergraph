// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package chatops

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/workergraph/workergraph/internal/store/memory"
)

// mockLLM implements LLMProvider for testing.
type mockLLM struct {
	expandResult *ExpandedQuery
	expandErr    error
}

func (m *mockLLM) ExpandQuery(_ context.Context, query string, state *SystemState) (*ExpandedQuery, error) {
	if m.expandErr != nil {
		return nil, m.expandErr
	}
	if m.expandResult != nil {
		return m.expandResult, nil
	}
	return &ExpandedQuery{
		OriginalQuery: query,
		Intent:        "test_intent",
		Confidence:    0.9,
		Explanation:   "test explanation",
	}, nil
}

func (m *mockLLM) GenerateInvestigation(_ context.Context, _ IncidentContext) (string, error) {
	return "investigation result", nil
}

func newTestEngine() *NLOpsEngine {
	memStore := memory.NewStore()
	parser := NewParser(memStore.Queues(), memStore.Incidents(), memStore.Workers())
	return NewNLOpsEngine(parser, nil)
}

func newTestEngineWithLLM(llm LLMProvider) *NLOpsEngine {
	memStore := memory.NewStore()
	parser := NewParser(memStore.Queues(), memStore.Incidents(), memStore.Workers())
	return NewNLOpsEngine(parser, llm)
}

// --- ValidateStructuredQuery tests ---

func TestValidateStructuredQuery_ValidQuery(t *testing.T) {
	t.Parallel()
	sq := StructuredQuery{
		Entity: "queue",
		Action: "list",
		Limit:  100,
	}
	if err := ValidateStructuredQuery(sq); err != nil {
		t.Fatalf("valid query should pass: %v", err)
	}
}

func TestValidateStructuredQuery_InvalidEntity(t *testing.T) {
	t.Parallel()
	sq := StructuredQuery{Entity: "badentity", Action: "list"}
	err := ValidateStructuredQuery(sq)
	if err == nil {
		t.Fatal("expected error for invalid entity")
	}
	if !strings.Contains(err.Error(), "invalid entity") {
		t.Fatalf("error should mention invalid entity: %v", err)
	}
}

func TestValidateStructuredQuery_InvalidAction(t *testing.T) {
	t.Parallel()
	sq := StructuredQuery{Entity: "queue", Action: "delete"}
	err := ValidateStructuredQuery(sq)
	if err == nil {
		t.Fatal("expected error for invalid action")
	}
}

func TestValidateStructuredQuery_LimitExceedsMax(t *testing.T) {
	t.Parallel()
	sq := StructuredQuery{Entity: "queue", Action: "list", Limit: 1001}
	err := ValidateStructuredQuery(sq)
	if err == nil {
		t.Fatal("expected error when limit > 1000")
	}
	if !strings.Contains(err.Error(), "1000") {
		t.Fatalf("error should mention max limit: %v", err)
	}
}

func TestValidateStructuredQuery_LimitExactly1000(t *testing.T) {
	t.Parallel()
	sq := StructuredQuery{Entity: "queue", Action: "list", Limit: 1000}
	if err := ValidateStructuredQuery(sq); err != nil {
		t.Fatalf("limit of exactly 1000 should be valid: %v", err)
	}
}

func TestValidateStructuredQuery_SQLInjection(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		filters map[string]string
	}{
		{"semicolon", map[string]string{"status'; DROP TABLE": "x"}},
		{"single_quote", map[string]string{"name'--": "x"}},
		{"double_quote", map[string]string{`name"`: "x"}},
		{"backslash", map[string]string{`name\`: "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sq := StructuredQuery{
				Entity:  "queue",
				Action:  "list",
				Filters: tt.filters,
			}
			err := ValidateStructuredQuery(sq)
			if err == nil {
				t.Fatalf("expected rejection of injection attempt %q", tt.name)
			}
			if !strings.Contains(err.Error(), "invalid filter key") {
				t.Fatalf("error should mention invalid filter key: %v", err)
			}
		})
	}
}

func TestValidateStructuredQuery_AllValidEntities(t *testing.T) {
	t.Parallel()
	validEntities := []string{"queue", "incident", "worker", "job", "deployment", "slo"}
	for _, entity := range validEntities {
		t.Run(entity, func(t *testing.T) {
			t.Parallel()
			sq := StructuredQuery{Entity: entity, Action: "list"}
			if err := ValidateStructuredQuery(sq); err != nil {
				t.Fatalf("entity %q should be valid: %v", entity, err)
			}
		})
	}
}

func TestValidateStructuredQuery_AllValidActions(t *testing.T) {
	t.Parallel()
	validActions := []string{"list", "get", "count", "compare"}
	for _, action := range validActions {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			sq := StructuredQuery{Entity: "queue", Action: action}
			if err := ValidateStructuredQuery(sq); err != nil {
				t.Fatalf("action %q should be valid: %v", action, err)
			}
		})
	}
}

// --- ProcessQuery tests ---

func TestProcessQuery_BasicQuery(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	result, err := engine.ProcessQuery(context.Background(), "show queues")
	if err != nil {
		t.Fatalf("ProcessQuery failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.Query != "show queues" {
		t.Fatalf("expected query in result, got %q", result.Query)
	}
}

func TestProcessQuery_WithLLMFallback(t *testing.T) {
	t.Parallel()
	llm := &mockLLM{
		expandResult: &ExpandedQuery{
			OriginalQuery: "complex query",
			Intent:        "custom_intent",
			Confidence:    0.95,
			Explanation:   "LLM explanation",
		},
	}
	engine := newTestEngineWithLLM(llm)

	// A nonsensical query that the parser won't match well
	result, err := engine.ProcessQuery(context.Background(), "xyzzy nonsense query 123")
	if err != nil {
		t.Fatalf("ProcessQuery failed: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

// --- Conversation tests ---

func TestStartConversation(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	conv := engine.StartConversation("user-1", "slack")
	if conv == nil {
		t.Fatal("expected non-nil conversation")
	}
	if conv.UserID != "user-1" {
		t.Fatalf("expected user-1, got %s", conv.UserID)
	}
	if conv.Channel != "slack" {
		t.Fatalf("expected slack channel, got %s", conv.Channel)
	}
	if !strings.HasPrefix(conv.ID, "conv-") {
		t.Fatalf("expected conv- prefix, got %s", conv.ID)
	}
}

func TestContinueConversation_MultiTurn(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	conv := engine.StartConversation("user-1", "slack")
	msg1, err := engine.ContinueConversation(context.Background(), conv.ID, "show queues")
	if err != nil {
		t.Fatalf("first message failed: %v", err)
	}
	if msg1.Role != "assistant" {
		t.Fatalf("expected assistant role, got %s", msg1.Role)
	}

	msg2, err := engine.ContinueConversation(context.Background(), conv.ID, "how many?")
	if err != nil {
		t.Fatalf("second message failed: %v", err)
	}
	if msg2 == nil {
		t.Fatal("expected non-nil response")
	}

	got, ok := engine.GetConversation(conv.ID)
	if !ok {
		t.Fatal("conversation should exist")
	}
	// 2 user messages + 2 assistant responses = 4
	if len(got.Messages) != 4 {
		t.Fatalf("expected 4 messages, got %d", len(got.Messages))
	}
}

func TestContinueConversation_NotFound(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	_, err := engine.ContinueConversation(context.Background(), "nonexistent", "hello")
	if err == nil {
		t.Fatal("expected error for nonexistent conversation")
	}
}

func TestGetConversation_NotFound(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()
	_, ok := engine.GetConversation("nonexistent")
	if ok {
		t.Fatal("expected false for nonexistent conversation")
	}
}

// --- ProcessBotMessage tests ---

func TestProcessBotMessage_Slack(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	msg := BotMessage{
		Channel:  "C123",
		UserID:   "U456",
		Text:     "show queues",
		ThreadTS: "ts123",
	}

	resp, err := engine.ProcessBotMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("ProcessBotMessage failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if resp.ThreadTS != "ts123" {
		t.Fatalf("expected ThreadTS preserved, got %q", resp.ThreadTS)
	}
	if len(resp.Suggestions) == 0 {
		t.Fatal("expected context-aware suggestions")
	}
}

func TestProcessBotMessage_Teams(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	msg := BotMessage{
		Channel: "teams-channel",
		UserID:  "user@org.com",
		Text:    "system summary",
	}

	resp, err := engine.ProcessBotMessage(context.Background(), msg)
	if err != nil {
		t.Fatalf("ProcessBotMessage failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
}

// --- ContextAwareSuggestions tests ---

func TestContextAwareSuggestions_EmptyState(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	suggestions := engine.ContextAwareSuggestions()
	if len(suggestions) == 0 {
		t.Fatal("should return default suggestions when state is empty")
	}
	// Default suggestions when no issues
	found := false
	for _, s := range suggestions {
		if strings.Contains(s, "System summary") || strings.Contains(s, "Show all queues") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected default suggestions, got %v", suggestions)
	}
}

func TestContextAwareSuggestions_DegradedState(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	engine.UpdateSystemState(SystemState{
		DegradedQueues:  3,
		ActiveIncidents: 1,
		OfflineWorkers:  2,
		TopRiskQueues:   []string{"payments-queue"},
	})

	suggestions := engine.ContextAwareSuggestions()
	if len(suggestions) < 3 {
		t.Fatalf("expected multiple suggestions for degraded state, got %d", len(suggestions))
	}

	hasDegraded := false
	for _, s := range suggestions {
		if strings.Contains(s, "degraded") {
			hasDegraded = true
		}
	}
	if !hasDegraded {
		t.Fatalf("suggestions should mention degraded queues, got %v", suggestions)
	}
}

// --- UpdateSystemState tests ---

func TestUpdateSystemState(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	state := SystemState{DegradedQueues: 5, ActiveIncidents: 2}
	engine.UpdateSystemState(state)

	got := engine.getSystemState()
	if got.DegradedQueues != 5 {
		t.Fatalf("expected 5 degraded queues, got %d", got.DegradedQueues)
	}
	if got.UpdatedAt.IsZero() {
		t.Fatal("UpdatedAt should be set")
	}
}

// --- Concurrent access tests ---

func TestConcurrent_ConversationAccess(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conv := engine.StartConversation("user", "slack")
			_, _ = engine.ContinueConversation(context.Background(), conv.ID, "show queues")
			engine.GetConversation(conv.ID)
		}(i)
	}
	wg.Wait()
}

func TestConcurrent_SystemStateUpdate(t *testing.T) {
	t.Parallel()
	engine := newTestEngine()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			engine.UpdateSystemState(SystemState{DegradedQueues: 1})
		}()
		go func() {
			defer wg.Done()
			_ = engine.ContextAwareSuggestions()
		}()
	}
	wg.Wait()
}
