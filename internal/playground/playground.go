// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package playground provides pre-seeded demo data and guided walkthrough
// support for the WorkerGraph hosted playground environment.
package playground

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Scenario identifies a pre-built demo scenario.
type Scenario string

const (
	ScenarioEcommerce       Scenario = "ecommerce"
	ScenarioPaymentStorm    Scenario = "payment_storm"
	ScenarioRetryStorm      Scenario = "retry_storm"
	ScenarioStalledWebhooks Scenario = "stalled_webhooks"
)

// SeedConfig configures the demo data seeder.
type SeedConfig struct {
	Scenarios     []Scenario `yaml:"scenarios" json:"scenarios"`
	QueueCount    int        `yaml:"queue_count" json:"queue_count"`
	WorkerCount   int        `yaml:"worker_count" json:"worker_count"`
	IncidentCount int        `yaml:"incident_count" json:"incident_count"`
	WorkspaceID   string     `yaml:"workspace_id" json:"workspace_id"`
}

// DefaultSeedConfig returns defaults for demo seeding.
func DefaultSeedConfig() SeedConfig {
	return SeedConfig{
		Scenarios:     []Scenario{ScenarioEcommerce},
		QueueCount:    8,
		WorkerCount:   12,
		IncidentCount: 3,
		WorkspaceID:   "demo",
	}
}

// Seeder populates stores with realistic demo data.
type Seeder struct {
	queues    store.QueueStore
	jobs      store.JobStore
	workers   store.WorkerStore
	incidents store.IncidentStore
	cfg       SeedConfig
}

// NewSeeder creates a demo data seeder.
func NewSeeder(
	queues store.QueueStore,
	jobs store.JobStore,
	workers store.WorkerStore,
	incidents store.IncidentStore,
	cfg SeedConfig,
) *Seeder {
	return &Seeder{
		queues:    queues,
		jobs:      jobs,
		workers:   workers,
		incidents: incidents,
		cfg:       cfg,
	}
}

// Seed populates all stores with demo data for configured scenarios.
func (s *Seeder) Seed(ctx context.Context) error {
	for _, scenario := range s.cfg.Scenarios {
		switch scenario {
		case ScenarioEcommerce:
			if err := s.seedEcommerce(ctx); err != nil {
				return fmt.Errorf("seed ecommerce: %w", err)
			}
		case ScenarioPaymentStorm:
			if err := s.seedPaymentStorm(ctx); err != nil {
				return fmt.Errorf("seed payment storm: %w", err)
			}
		case ScenarioRetryStorm:
			if err := s.seedRetryStorm(ctx); err != nil {
				return fmt.Errorf("seed retry storm: %w", err)
			}
		case ScenarioStalledWebhooks:
			if err := s.seedStalledWebhooks(ctx); err != nil {
				return fmt.Errorf("seed stalled webhooks: %w", err)
			}
		}
	}
	return nil
}

func (s *Seeder) seedEcommerce(ctx context.Context) error {
	wsID := s.cfg.WorkspaceID

	queues := []domain.Queue{
	}
	for _, q := range queues {
		if err := s.queues.UpsertQueue(ctx, q); err != nil {
			return err
		}
	}

	statuses := []domain.WorkerStatus{domain.WorkerStatusBusy, domain.WorkerStatusBusy, domain.WorkerStatusBusy, domain.WorkerStatusIdle, domain.WorkerStatusOffline}
	for i := 0; i < s.cfg.WorkerCount; i++ {
		w := domain.Worker{
			ID:          fmt.Sprintf("w-%d", i),
			WorkspaceID: wsID,
			PoolID:      fmt.Sprintf("pool-%d", i%3),
			Host:    fmt.Sprintf("worker-%d.prod.internal", i),
			Status:      statuses[i%len(statuses)],
			Occupancy:   0.3 + rand.Float64()*0.6,
		}
		if err := s.workers.UpsertWorker(ctx, w); err != nil {
			return err
		}
	}

	incidents := []domain.Incident{
	}
	for _, inc := range incidents {
		if err := s.incidents.UpsertIncident(ctx, inc); err != nil {
			return err
		}
	}
	return nil
}

func (s *Seeder) seedPaymentStorm(ctx context.Context) error {
	q := domain.Queue{
		ID: "q-payments-storm", WorkspaceID: s.cfg.WorkspaceID, Name: "payments_high_volume",
		Technology: domain.TechnologySidekiq, Status: domain.QueueStatusDegraded,
	}
	return s.queues.UpsertQueue(ctx, q)
}

func (s *Seeder) seedRetryStorm(ctx context.Context) error {
	q := domain.Queue{
		ID: "q-retry-storm", WorkspaceID: s.cfg.WorkspaceID, Name: "api_callbacks",
		Technology: domain.TechnologyBullMQ, Status: domain.QueueStatusDegraded,
	}
	return s.queues.UpsertQueue(ctx, q)
}

func (s *Seeder) seedStalledWebhooks(ctx context.Context) error {
	q := domain.Queue{
		ID: "q-stalled-hooks", WorkspaceID: s.cfg.WorkspaceID, Name: "partner_webhooks",
		Technology: domain.TechnologyCelery, Status: domain.QueueStatusStalled,
	}
	return s.queues.UpsertQueue(ctx, q)
}

// WalkthroughStep defines a step in the guided walkthrough tutorial.
type WalkthroughStep struct {
	Order       int    `json:"order"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Target      string `json:"target"`
	Action      string `json:"action"`
}

// DefaultWalkthrough returns the guided tutorial steps.
func DefaultWalkthrough() []WalkthroughStep {
	return []WalkthroughStep{
		{Order: 1, Title: "Welcome to WorkerGraph", Description: "This demo shows a simulated e-commerce platform with multiple queue systems.", Target: "dashboard", Action: "observe"},
		{Order: 2, Title: "Queue Health Overview", Description: "Notice the payments queue is degraded and webhooks are stalled.", Target: "/v1/queues", Action: "navigate"},
		{Order: 3, Title: "Active Incidents", Description: "WorkerGraph has automatically detected 3 incidents.", Target: "/v1/incidents", Action: "navigate"},
		{Order: 4, Title: "Root Cause Analysis", Description: "Click on the payment backlog incident to see AI-powered root cause analysis.", Target: "/v1/incidents/inc-payment-backlog/root-cause", Action: "click"},
		{Order: 5, Title: "Transaction Tracing", Description: "View cross-queue transaction flows.", Target: "/v1/traces", Action: "navigate"},
		{Order: 6, Title: "Remediation", Description: "WorkerGraph can automatically plan and execute remediation steps.", Target: "/v1/remediations/plan", Action: "navigate"},
		{Order: 7, Title: "Deploy Your Own", Description: "Ready to monitor your own queues? Deploy WorkerGraph with a single command.", Target: "deploy", Action: "cta"},
	}
}

// SessionConfig configures ephemeral playground sessions.
type SessionConfig struct {
	MaxDuration time.Duration `yaml:"max_duration" json:"max_duration"`
	MaxSessions int           `yaml:"max_sessions" json:"max_sessions"`
}

// DefaultSessionConfig returns defaults for playground sessions.
func DefaultSessionConfig() SessionConfig {
	return SessionConfig{
		MaxDuration: 30 * time.Minute,
		MaxSessions: 100,
	}
}
