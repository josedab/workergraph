// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package policy

import (
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		policy  domain.Policy
		wantErr bool
	}{
		{
			name: "valid policy",
			policy: domain.Policy{
				ID: "pol-1", ActionType: "pause_queue", Scope: "queue:orders",
				ApprovalMode: domain.ApprovalModeRequireOperator, MaxBatchSize: 5,
			},
			wantErr: false,
		},
		{
			name: "valid with auto_approve",
			policy: domain.Policy{
				ID: "pol-2", ActionType: "scale_workers", Scope: "*",
				ApprovalMode: domain.ApprovalModeAutoApprove, MaxBatchSize: 0,
			},
			wantErr: false,
		},
		{
			name: "valid with empty approval_mode",
			policy: domain.Policy{
				ID: "pol-3", ActionType: "pause_queue", Scope: "queue:payments",
			},
			wantErr: false,
		},
		{
			name:    "missing id",
			policy:  domain.Policy{ActionType: "pause_queue", Scope: "queue:orders"},
			wantErr: true,
		},
		{
			name:    "missing action_type",
			policy:  domain.Policy{ID: "pol-1", Scope: "queue:orders"},
			wantErr: true,
		},
		{
			name:    "missing scope",
			policy:  domain.Policy{ID: "pol-1", ActionType: "pause_queue"},
			wantErr: true,
		},
		{
			name: "invalid approval_mode",
			policy: domain.Policy{
				ID: "pol-1", ActionType: "pause_queue", Scope: "queue:orders",
				ApprovalMode: "bogus",
			},
			wantErr: true,
		},
		{
			name: "negative max_batch_size",
			policy: domain.Policy{
				ID: "pol-1", ActionType: "pause_queue", Scope: "queue:orders",
				MaxBatchSize: -1,
			},
			wantErr: true,
		},
		{
			name:    "multiple errors",
			policy:  domain.Policy{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := Validate(tt.policy)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestMatches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		policy     domain.Policy
		actionType string
		scope      string
		want       bool
	}{
		{
			name:       "exact match",
			policy:     domain.Policy{ActionType: "pause_queue", Scope: "queue:orders"},
			actionType: "pause_queue",
			scope:      "queue:orders",
			want:       true,
		},
		{
			name:       "wildcard scope",
			policy:     domain.Policy{ActionType: "pause_queue", Scope: "*"},
			actionType: "pause_queue",
			scope:      "queue:anything",
			want:       true,
		},
		{
			name:       "action mismatch",
			policy:     domain.Policy{ActionType: "pause_queue", Scope: "queue:orders"},
			actionType: "scale_workers",
			scope:      "queue:orders",
			want:       false,
		},
		{
			name:       "scope mismatch",
			policy:     domain.Policy{ActionType: "pause_queue", Scope: "queue:orders"},
			actionType: "pause_queue",
			scope:      "queue:payments",
			want:       false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Matches(tt.policy, tt.actionType, tt.scope); got != tt.want {
				t.Errorf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRequiresApproval(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mode   domain.ApprovalMode
		want   bool
	}{
		{"auto_approve", domain.ApprovalModeAutoApprove, false},
		{"empty", "", false},
		{"require_operator", domain.ApprovalModeRequireOperator, true},
		{"require_owner", domain.ApprovalModeRequireOwner, true},
		{"require_admin", domain.ApprovalModeRequireAdmin, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := domain.Policy{ApprovalMode: tt.mode}
			if got := RequiresApproval(p); got != tt.want {
				t.Errorf("RequiresApproval() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFilterByActionType(t *testing.T) {
	t.Parallel()
	policies := []domain.Policy{
		{ID: "1", ActionType: "pause_queue"},
		{ID: "2", ActionType: "scale_workers"},
		{ID: "3", ActionType: "pause_queue"},
	}

	result := FilterByActionType(policies, "pause_queue")
	if len(result) != 2 {
		t.Errorf("expected 2 policies, got %d", len(result))
	}

	result = FilterByActionType(policies, "nonexistent")
	if len(result) != 0 {
		t.Errorf("expected 0 policies, got %d", len(result))
	}

	result = FilterByActionType(nil, "pause_queue")
	if len(result) != 0 {
		t.Errorf("expected 0 policies for nil input, got %d", len(result))
	}
}

func TestFindMatching(t *testing.T) {
	t.Parallel()
	policies := []domain.Policy{
		{ID: "1", ActionType: "pause_queue", Scope: "queue:orders"},
		{ID: "2", ActionType: "scale_workers", Scope: "*"},
		{ID: "3", ActionType: "pause_queue", Scope: "*"},
	}

	t.Run("exact match returns first", func(t *testing.T) {
		p, ok := FindMatching(policies, "pause_queue", "queue:orders")
		if !ok || p.ID != "1" {
			t.Errorf("expected policy 1, got %v, ok=%v", p.ID, ok)
		}
	})

	t.Run("wildcard fallback", func(t *testing.T) {
		p, ok := FindMatching(policies, "scale_workers", "queue:anything")
		if !ok || p.ID != "2" {
			t.Errorf("expected policy 2, got %v, ok=%v", p.ID, ok)
		}
	})

	t.Run("no match", func(t *testing.T) {
		_, ok := FindMatching(policies, "delete_queue", "queue:orders")
		if ok {
			t.Error("expected no match")
		}
	})

	t.Run("empty list", func(t *testing.T) {
		_, ok := FindMatching(nil, "pause_queue", "queue:orders")
		if ok {
			t.Error("expected no match for nil list")
		}
	})
}
