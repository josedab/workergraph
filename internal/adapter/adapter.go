// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package adapter defines the Adapter interface and shared types for queue system integrations.
package adapter

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// Adapter is the primary extension point for integrating external worker
// systems (e.g. Sidekiq, Celery, BullMQ) with WorkerGraph. Implementations
// must provide polling and/or streaming ingestion of domain envelopes, along
// with a health-check endpoint.
type Adapter interface {
	// Name returns the unique identifier for this adapter instance.
	Name() string
	// Kind returns the adapter technology type (e.g. "sidekiq", "celery").
	Kind() string
	// Poll fetches envelopes produced since the given time.
	Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error)
	// Stream continuously pushes envelopes into the provided sink channel.
	// It returns a done channel that is closed when the streaming goroutine exits.
	Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error)
	// Health reports the current health status of the adapter's upstream connection.
	Health(ctx context.Context) (HealthStatus, error)
}

// HealthStatus represents the result of an adapter health check.
type HealthStatus struct {
	Healthy     bool      `json:"healthy"`
	Message     string    `json:"message"`
	LastCheckAt time.Time `json:"last_check_at"`
}

// Registry is a thread-safe container for named Adapter instances. It is
// the central point through which the server discovers and manages adapters.
type Registry struct {
	adapters map[string]Adapter
	mu       sync.RWMutex
}

// NewRegistry creates an empty adapter registry.
func NewRegistry() *Registry {
	return &Registry{adapters: make(map[string]Adapter)}
}

// Register adds an adapter to the registry. It returns an error if the
// adapter is nil, has an empty name, or a name that is already registered.
func (r *Registry) Register(a Adapter) error {
	if a == nil {
		return errors.New("adapter is nil")
	}

	name := a.Name()
	if name == "" {
		return errors.New("adapter name is required")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.adapters == nil {
		r.adapters = make(map[string]Adapter)
	}

	if _, exists := r.adapters[name]; exists {
		return fmt.Errorf("adapter %q already registered", name)
	}

	r.adapters[name] = a
	return nil
}

// Get returns the adapter with the given name and true, or (nil, false) if
// no adapter with that name is registered.
func (r *Registry) Get(name string) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	a, ok := r.adapters[name]
	return a, ok
}

// List returns all registered adapters sorted alphabetically by name.
func (r *Registry) List() []Adapter {
	r.mu.RLock()
	defer r.mu.RUnlock()

	adapters := make([]Adapter, 0, len(r.adapters))
	for _, a := range r.adapters {
		adapters = append(adapters, a)
	}

	sort.Slice(adapters, func(i, j int) bool {
		return adapters[i].Name() < adapters[j].Name()
	})

	return adapters
}

// HealthAll checks the health of every registered adapter concurrently and
// returns a map of adapter name to HealthStatus. Adapters that return an
// error are reported as unhealthy.
func (r *Registry) HealthAll(ctx context.Context) map[string]HealthStatus {
	statuses := make(map[string]HealthStatus)

	for _, a := range r.List() {
		status, err := a.Health(ctx)
		if err != nil {
			slog.Error("adapter health check failed", "adapter", a.Name(), "error", err)
			statuses[a.Name()] = HealthStatus{
				Healthy:     false,
				Message:     "health check failed",
				LastCheckAt: time.Now().UTC(),
			}
			continue
		}

		if status.LastCheckAt.IsZero() {
			status.LastCheckAt = time.Now().UTC()
		}

		statuses[a.Name()] = status
	}

	return statuses
}
