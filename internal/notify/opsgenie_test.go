// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"testing"
	"time"
)

func TestNewOpsGenieSubscriber_ReturnsNonNil(t *testing.T) {
	t.Parallel()
	sub := NewOpsGenieSubscriber(OpsGenieConfig{
		APIKey: "test-key",
	})
	if sub == nil {
		t.Fatal("expected non-nil OpsGenieSubscriber")
	}
}

func TestOpsGenieSubscriber_Name(t *testing.T) {
	t.Parallel()
	sub := NewOpsGenieSubscriber(OpsGenieConfig{})
	if sub.Name() != "opsgenie" {
		t.Errorf("expected 'opsgenie', got %q", sub.Name())
	}
}

func TestNewOpsGenieSubscriber_DefaultTimeout(t *testing.T) {
	t.Parallel()
	sub := NewOpsGenieSubscriber(OpsGenieConfig{APIKey: "k"})
	if sub.client.Timeout != 10*time.Second {
		t.Errorf("expected 10s default timeout, got %v", sub.client.Timeout)
	}
}

func TestNewOpsGenieSubscriber_DefaultAPIURL(t *testing.T) {
	t.Parallel()
	sub := NewOpsGenieSubscriber(OpsGenieConfig{APIKey: "k"})
	if sub.cfg.APIURL != "https://api.opsgenie.com" {
		t.Errorf("expected default API URL, got %q", sub.cfg.APIURL)
	}
}

func TestNewOnCallResolver_ReturnsNonNil(t *testing.T) {
	t.Parallel()
	r := NewOnCallResolver()
	if r == nil {
		t.Fatal("expected non-nil OnCallResolver")
	}
}

func TestOnCallResolver_ResolveOnCall_NoSchedule(t *testing.T) {
	t.Parallel()
	r := NewOnCallResolver()
	members := r.ResolveOnCall("nonexistent", time.Now())
	if members != nil {
		t.Errorf("expected nil for unknown team, got %v", members)
	}
}

func TestOnCallResolver_ResolveOnCall_WithSchedule(t *testing.T) {
	t.Parallel()
	r := NewOnCallResolver()
	r.AddSchedule(OnCallSchedule{
		TeamID: "team-1",
		Rotations: []ScheduleRotationSlot{
			{
				Name:      "default",
				StartHour: 0,
				EndHour:   24,
				Members:   []string{"alice", "bob"},
			},
		},
	})
	at := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	members := r.ResolveOnCall("team-1", at)
	if len(members) != 2 {
		t.Errorf("expected 2 members, got %d", len(members))
	}
}

func TestNewOwnerMatcher_ReturnsNonNil(t *testing.T) {
	t.Parallel()
	m := NewOwnerMatcher()
	if m == nil {
		t.Fatal("expected non-nil OwnerMatcher")
	}
}

func TestOwnerMatcher_ResolveChannels_Unknown(t *testing.T) {
	t.Parallel()
	m := NewOwnerMatcher()
	channels := m.ResolveChannels("unknown")
	if channels != nil {
		t.Errorf("expected nil for unknown owner, got %v", channels)
	}
}

func TestOwnerMatcher_ResolveChannels_Registered(t *testing.T) {
	t.Parallel()
	m := NewOwnerMatcher()
	m.Register("team-1", OwnerMapping{
		SlackChannel: "#alerts",
		PagerDutyKey: "pd-key",
	})
	channels := m.ResolveChannels("team-1")
	if len(channels) != 2 {
		t.Errorf("expected 2 channels, got %d", len(channels))
	}
}
