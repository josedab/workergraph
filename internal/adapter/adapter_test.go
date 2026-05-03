// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package adapter

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

// stubAdapter implements Adapter for testing.
type stubAdapter struct {
	name    string
	kind    string
	healthy bool
	err     error
}

func (s *stubAdapter) Name() string { return s.name }
func (s *stubAdapter) Kind() string { return s.kind }
func (s *stubAdapter) Poll(_ context.Context, _ time.Time) ([]domain.Envelope, error) {
	return nil, nil
}
func (s *stubAdapter) Stream(_ context.Context, _ chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	close(done)
	return done, nil
}
func (s *stubAdapter) Health(_ context.Context) (HealthStatus, error) {
	if s.err != nil {
		return HealthStatus{}, s.err
	}
	return HealthStatus{Healthy: s.healthy, Message: "ok", LastCheckAt: time.Now().UTC()}, nil
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name    string
		adapter Adapter
		wantErr bool
		errMsg  string
	}{
		{name: "nil adapter", adapter: nil, wantErr: true, errMsg: "adapter is nil"},
		{name: "empty name", adapter: &stubAdapter{name: "", kind: "test"}, wantErr: true, errMsg: "adapter name is required"},
		{name: "valid adapter", adapter: &stubAdapter{name: "sidekiq-1", kind: "sidekiq"}, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := NewRegistry()
			err := r.Register(tt.adapter)
			if tt.wantErr {
				if err == nil || err.Error() != tt.errMsg {
					t.Fatalf("expected error %q, got %v", tt.errMsg, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	// Duplicate name
	t.Run("duplicate name", func(t *testing.T) {
		t.Parallel()
		r := NewRegistry()
		require.NoError(t, r.Register(&stubAdapter{name: "dup", kind: "test"}))
		err := r.Register(&stubAdapter{name: "dup", kind: "test"})
		if err == nil {
			t.Fatal("expected error for duplicate name")
		}
	})
}

func TestGet(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Register(&stubAdapter{name: "found", kind: "test"}))

	a, ok := r.Get("found")
	if !ok || a == nil {
		t.Fatal("expected to find adapter 'found'")
	}

	_, ok = r.Get("missing")
	if ok {
		t.Fatal("expected not to find adapter 'missing'")
	}
}

func TestListSorted(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Register(&stubAdapter{name: "charlie", kind: "test"}))
	require.NoError(t, r.Register(&stubAdapter{name: "alpha", kind: "test"}))
	require.NoError(t, r.Register(&stubAdapter{name: "bravo", kind: "test"}))

	adapters := r.List()
	if len(adapters) != 3 {
		t.Fatalf("expected 3 adapters, got %d", len(adapters))
	}
	if adapters[0].Name() != "alpha" || adapters[1].Name() != "bravo" || adapters[2].Name() != "charlie" {
		t.Fatalf("adapters not sorted: %v", []string{adapters[0].Name(), adapters[1].Name(), adapters[2].Name()})
	}
}

func TestHealthAll(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Register(&stubAdapter{name: "healthy", kind: "test", healthy: true}))
	require.NoError(t, r.Register(&stubAdapter{name: "failing", kind: "test", err: errors.New("connection refused")}))

	statuses := r.HealthAll(context.Background())
	if len(statuses) != 2 {
		t.Fatalf("expected 2 statuses, got %d", len(statuses))
	}
	if !statuses["healthy"].Healthy {
		t.Fatal("expected 'healthy' adapter to be healthy")
	}
	if statuses["failing"].Healthy {
		t.Fatal("expected 'failing' adapter to be unhealthy")
	}
	if statuses["failing"].Message != "health check failed" {
		t.Fatalf("expected error message, got %q", statuses["failing"].Message)
	}
}

func TestConcurrentRegisterAndGet(t *testing.T) {
	r := NewRegistry()
	const goroutines = 20

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			name := "adapter-" + string(rune('a'+i))
			require.NoError(t, r.Register(&stubAdapter{name: name, kind: "test"}))
			r.Get(name)
			r.List()
		}(i)
	}
	wg.Wait()
}
