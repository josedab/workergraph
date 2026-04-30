// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain_test

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestListResponse_Instantiation(t *testing.T) {
	t.Parallel()
	resp := domain.ListResponse[string]{
		Data: []string{"a", "b"},
		Meta: domain.ResponseMeta{
			Count:       2,
			GeneratedAt: time.Now().UTC(),
		},
	}
	if len(resp.Data) != 2 {
		t.Errorf("expected 2 items, got %d", len(resp.Data))
	}
	if resp.Meta.Count != 2 {
		t.Errorf("expected count 2, got %d", resp.Meta.Count)
	}
}

func TestGraphResponse_ZeroValue(t *testing.T) {
	t.Parallel()
	var gr domain.GraphResponse
	if gr.Nodes != nil {
		t.Error("expected Nodes to default to nil")
	}
	if gr.Edges != nil {
		t.Error("expected Edges to default to nil")
	}
}

func TestGraphNode_FieldAssignment(t *testing.T) {
	t.Parallel()
	n := domain.GraphNode{
		Type: "queue",
		ID:   "q-1",
		Attributes: map[string]interface{}{
			"name": "default",
		},
	}
	if n.Type != "queue" {
		t.Error("expected Type to be 'queue'")
	}
}

func TestErrorResponse_FieldAssignment(t *testing.T) {
	t.Parallel()
	e := domain.ErrorResponse{
		Code:    404,
		Message: "not found",
		Details: "entity missing",
	}
	if e.Code != 404 {
		t.Errorf("expected code 404, got %d", e.Code)
	}
}
