package adapter

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

type Adapter interface {
	Name() string
	Kind() string
	Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error)
	Stream(ctx context.Context, sink chan<- domain.Envelope) error
	Health(ctx context.Context) (HealthStatus, error)
}

type HealthStatus struct {
	Healthy     bool      `json:"healthy"`
	Message     string    `json:"message"`
	LastCheckAt time.Time `json:"last_check_at"`
}

type Registry struct {
	adapters map[string]Adapter
	mu       sync.RWMutex
}

func NewRegistry() *Registry {
	return &Registry{adapters: make(map[string]Adapter)}
}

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

func (r *Registry) Get(name string) (Adapter, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	a, ok := r.adapters[name]
	return a, ok
}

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

func (r *Registry) HealthAll(ctx context.Context) map[string]HealthStatus {
	statuses := make(map[string]HealthStatus)

	for _, a := range r.List() {
		status, err := a.Health(ctx)
		if err != nil {
			statuses[a.Name()] = HealthStatus{
				Healthy:     false,
				Message:     err.Error(),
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
