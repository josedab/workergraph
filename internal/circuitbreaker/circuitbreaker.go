// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package circuitbreaker provides circuit breaker patterns for adapter connections
// and chaos engineering injection for testing detection engines and remediation.
package circuitbreaker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// State represents the circuit breaker state.
type State string

const (
	StateClosed   State = "closed"
	StateOpen     State = "open"
	StateHalfOpen State = "half-open"
)

var (
	ErrCircuitOpen = errors.New("circuit breaker is open")
	ErrNotFound    = errors.New("circuit breaker not found")
)

// Config configures a circuit breaker instance.
type Config struct {
	Name               string        `json:"name" yaml:"name"`
	FailureThreshold   int           `json:"failure_threshold" yaml:"failure_threshold"`
	SuccessThreshold   int           `json:"success_threshold" yaml:"success_threshold"`
	OpenTimeout        time.Duration `json:"open_timeout" yaml:"open_timeout"`
	HalfOpenMaxCalls   int           `json:"half_open_max_calls" yaml:"half_open_max_calls"`
	SamplingWindow     time.Duration `json:"sampling_window" yaml:"sampling_window"`
}

// DefaultConfig returns sensible default configuration.
func DefaultConfig(name string) Config {
	return Config{
		Name:             name,
		FailureThreshold: 5,
		SuccessThreshold: 3,
		OpenTimeout:      30 * time.Second,
		HalfOpenMaxCalls: 3,
		SamplingWindow:   60 * time.Second,
	}
}

// Breaker implements the circuit breaker state machine.
type Breaker struct {
	cfg            Config
	mu             sync.Mutex
	state          State
	failures       int
	successes      int
	halfOpenCalls  int
	lastFailureAt  time.Time
	lastStateChange time.Time
	openedAt       time.Time
	listeners      []func(name string, from, to State)
}

// New creates a new circuit breaker with the given configuration.
func New(cfg Config) *Breaker {
	if cfg.FailureThreshold <= 0 {
		cfg.FailureThreshold = 5
	}
	if cfg.SuccessThreshold <= 0 {
		cfg.SuccessThreshold = 3
	}
	if cfg.OpenTimeout <= 0 {
		cfg.OpenTimeout = 30 * time.Second
	}
	if cfg.HalfOpenMaxCalls <= 0 {
		cfg.HalfOpenMaxCalls = 3
	}
	return &Breaker{
		cfg:             cfg,
		state:           StateClosed,
		lastStateChange: time.Now().UTC(),
	}
}

// OnStateChange registers a callback for state transitions.
func (b *Breaker) OnStateChange(fn func(name string, from, to State)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.listeners = append(b.listeners, fn)
}

// Allow checks if a request is allowed through the circuit breaker.
func (b *Breaker) Allow() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		return nil
	case StateOpen:
		if time.Since(b.openedAt) >= b.cfg.OpenTimeout {
			b.transitionTo(StateHalfOpen)
			b.halfOpenCalls = 1
			return nil
		}
		return ErrCircuitOpen
	case StateHalfOpen:
		if b.halfOpenCalls >= b.cfg.HalfOpenMaxCalls {
			return ErrCircuitOpen
		}
		b.halfOpenCalls++
		return nil
	}
	return nil
}

// RecordSuccess records a successful operation.
func (b *Breaker) RecordSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()

	switch b.state {
	case StateClosed:
		b.failures = 0
	case StateHalfOpen:
		b.successes++
		if b.successes >= b.cfg.SuccessThreshold {
			b.transitionTo(StateClosed)
			b.failures = 0
			b.successes = 0
		}
	}
}

// RecordFailure records a failed operation.
func (b *Breaker) RecordFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.lastFailureAt = time.Now().UTC()

	switch b.state {
	case StateClosed:
		b.failures++
		if b.failures >= b.cfg.FailureThreshold {
			b.transitionTo(StateOpen)
			b.openedAt = time.Now().UTC()
		}
	case StateHalfOpen:
		b.transitionTo(StateOpen)
		b.openedAt = time.Now().UTC()
		b.successes = 0
	}
}

// State returns the current circuit breaker state.
func (b *Breaker) GetState() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}

// Stats returns the current circuit breaker statistics.
func (b *Breaker) Stats() BreakerStats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return BreakerStats{
		Name:            b.cfg.Name,
		State:           b.state,
		Failures:        b.failures,
		Successes:       b.successes,
		LastFailureAt:   b.lastFailureAt,
		LastStateChange: b.lastStateChange,
	}
}

// BreakerStats contains circuit breaker statistics.
type BreakerStats struct {
	Name            string    `json:"name"`
	State           State     `json:"state"`
	Failures        int       `json:"failures"`
	Successes       int       `json:"successes"`
	LastFailureAt   time.Time `json:"last_failure_at,omitempty"`
	LastStateChange time.Time `json:"last_state_change"`
}

// Reset forces the circuit breaker back to closed state.
func (b *Breaker) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.transitionTo(StateClosed)
	b.failures = 0
	b.successes = 0
}

func (b *Breaker) transitionTo(newState State) {
	oldState := b.state
	b.state = newState
	b.lastStateChange = time.Now().UTC()
	slog.Info("circuit breaker state change", "name", b.cfg.Name, "from", oldState, "to", newState)
	for _, fn := range b.listeners {
		fn(b.cfg.Name, oldState, newState)
	}
}

// Execute runs a function through the circuit breaker.
func (b *Breaker) Execute(fn func() error) error {
	if err := b.Allow(); err != nil {
		return err
	}
	if err := fn(); err != nil {
		b.RecordFailure()
		return err
	}
	b.RecordSuccess()
	return nil
}

// Registry manages named circuit breakers for multiple adapters.
type Registry struct {
	mu       sync.RWMutex
	breakers map[string]*Breaker
}

// NewRegistry creates a circuit breaker registry.
func NewRegistry() *Registry {
	return &Registry{breakers: make(map[string]*Breaker)}
}

// Get returns or creates a circuit breaker for the given name.
func (r *Registry) Get(name string) *Breaker {
	r.mu.RLock()
	if b, ok := r.breakers[name]; ok {
		r.mu.RUnlock()
		return b
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if b, ok := r.breakers[name]; ok {
		return b
	}
	b := New(DefaultConfig(name))
	r.breakers[name] = b
	return b
}

// Register adds a circuit breaker with custom config.
func (r *Registry) Register(cfg Config) *Breaker {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := New(cfg)
	r.breakers[cfg.Name] = b
	return b
}

// AllStats returns stats for all registered circuit breakers.
func (r *Registry) AllStats() []BreakerStats {
	r.mu.RLock()
	defer r.mu.RUnlock()
	stats := make([]BreakerStats, 0, len(r.breakers))
	for _, b := range r.breakers {
		stats = append(stats, b.Stats())
	}
	return stats
}

// ResetAll resets all circuit breakers to closed state.
func (r *Registry) ResetAll() {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, b := range r.breakers {
		b.Reset()
	}
}

// ChaosInjector simulates failures for testing detection and remediation.
type ChaosInjector struct {
	mu          sync.RWMutex
	experiments map[string]*ChaosExperiment
	dryRun      bool
	environment string
}

// ChaosExperiment defines a chaos experiment.
type ChaosExperiment struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Type        ChaosType     `json:"type"`
	Target      string        `json:"target"`
	Duration    time.Duration `json:"duration"`
	Started     bool          `json:"started"`
	StartedAt   time.Time     `json:"started_at,omitempty"`
	ExpiresAt   time.Time     `json:"expires_at,omitempty"`
	DryRun      bool          `json:"dry_run"`
	Description string        `json:"description,omitempty"`
}

// ChaosType represents the type of chaos injection.
type ChaosType string

const (
	ChaosQueueFailure      ChaosType = "queue_failure"
	ChaosWorkerCrash       ChaosType = "worker_crash"
	ChaosNetworkPartition  ChaosType = "network_partition"
	ChaosHighLatency       ChaosType = "high_latency"
	ChaosConnectionDrop    ChaosType = "connection_drop"
)

// NewChaosInjector creates a chaos injector with environment safety guards.
func NewChaosInjector(environment string, dryRun bool) *ChaosInjector {
	return &ChaosInjector{
		experiments: make(map[string]*ChaosExperiment),
		dryRun:      dryRun,
		environment: environment,
	}
}

// StartExperiment begins a chaos experiment (blocked in production without override).
func (ci *ChaosInjector) StartExperiment(ctx context.Context, exp ChaosExperiment) error {
	if ci.environment == "production" && !exp.DryRun && !ci.dryRun {
		return fmt.Errorf("chaos: experiments blocked in production (use dry_run: true)")
	}
	if exp.Duration <= 0 {
		exp.Duration = 5 * time.Minute
	}

	ci.mu.Lock()
	defer ci.mu.Unlock()

	exp.Started = true
	exp.StartedAt = time.Now().UTC()
	exp.ExpiresAt = exp.StartedAt.Add(exp.Duration)
	exp.DryRun = exp.DryRun || ci.dryRun
	ci.experiments[exp.ID] = &exp

	action := "INJECTING"
	if exp.DryRun {
		action = "DRY-RUN"
	}
	slog.Info("chaos: experiment started",
		"action", action,
		"id", exp.ID,
		"type", exp.Type,
		"target", exp.Target,
		"duration", exp.Duration,
	)
	return nil
}

// StopExperiment stops a running chaos experiment.
func (ci *ChaosInjector) StopExperiment(id string) error {
	ci.mu.Lock()
	defer ci.mu.Unlock()
	exp, ok := ci.experiments[id]
	if !ok {
		return fmt.Errorf("chaos: experiment %s not found", id)
	}
	exp.Started = false
	slog.Info("chaos: experiment stopped", "id", id)
	return nil
}

// IsAffected checks if a target is currently affected by a chaos experiment.
func (ci *ChaosInjector) IsAffected(target string, chaosType ChaosType) bool {
	ci.mu.RLock()
	defer ci.mu.RUnlock()
	now := time.Now()
	for _, exp := range ci.experiments {
		if exp.Started && exp.Target == target && exp.Type == chaosType && now.Before(exp.ExpiresAt) {
			return !exp.DryRun
		}
	}
	return false
}

// ActiveExperiments returns all running experiments.
func (ci *ChaosInjector) ActiveExperiments() []ChaosExperiment {
	ci.mu.RLock()
	defer ci.mu.RUnlock()
	now := time.Now()
	var active []ChaosExperiment
	for _, exp := range ci.experiments {
		if exp.Started && now.Before(exp.ExpiresAt) {
			active = append(active, *exp)
		}
	}
	return active
}

// ExpireCompleted removes expired experiments.
func (ci *ChaosInjector) ExpireCompleted() int {
	ci.mu.Lock()
	defer ci.mu.Unlock()
	now := time.Now()
	expired := 0
	for id, exp := range ci.experiments {
		if exp.Started && now.After(exp.ExpiresAt) {
			exp.Started = false
			delete(ci.experiments, id)
			expired++
		}
	}
	return expired
}

// ChaosPlaybook is a pre-built scenario for testing system resilience.
type ChaosPlaybook struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Steps       []ChaosExperiment `json:"steps"`
}

// DefaultPlaybooks returns pre-built chaos playbooks.
func DefaultPlaybooks() []ChaosPlaybook {
	return []ChaosPlaybook{
		{
			ID:          "queue-failure-cascade",
			Name:        "Queue Failure Cascade",
			Description: "Simulates progressive queue failures to test detection engines",
			Steps: []ChaosExperiment{
				{ID: "qfc-1", Name: "Primary queue failure", Type: ChaosQueueFailure, Target: "default", Duration: 2 * time.Minute, DryRun: true},
				{ID: "qfc-2", Name: "Worker crash", Type: ChaosWorkerCrash, Target: "worker-pool-1", Duration: 3 * time.Minute, DryRun: true},
			},
		},
		{
			ID:          "network-partition",
			Name:        "Network Partition",
			Description: "Simulates network split between adapters and Redis",
			Steps: []ChaosExperiment{
				{ID: "np-1", Name: "Redis connection drop", Type: ChaosConnectionDrop, Target: "redis-primary", Duration: 1 * time.Minute, DryRun: true},
				{ID: "np-2", Name: "High latency", Type: ChaosHighLatency, Target: "redis-primary", Duration: 5 * time.Minute, DryRun: true},
			},
		},
		{
			ID:          "worker-crash-recovery",
			Name:        "Worker Crash Recovery",
			Description: "Tests worker crash detection and remediation workflows",
			Steps: []ChaosExperiment{
				{ID: "wcr-1", Name: "Worker crash", Type: ChaosWorkerCrash, Target: "sidekiq-workers", Duration: 2 * time.Minute, DryRun: true},
				{ID: "wcr-2", Name: "Queue stall", Type: ChaosQueueFailure, Target: "critical", Duration: 3 * time.Minute, DryRun: true},
			},
		},
	}
}
