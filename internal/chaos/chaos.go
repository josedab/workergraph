// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package chaos provides fault injection and resilience testing for WorkerGraph.
package chaos

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"
)

// FaultType identifies the category of fault to inject.
type FaultType string

const (
	FaultQueueDelay      FaultType = "queue_delay"
	FaultWorkerCrash     FaultType = "worker_crash"
	FaultRedisPartition  FaultType = "redis_partition"
	FaultMessageCorrupt  FaultType = "message_corruption"
	FaultBacklogFlood    FaultType = "backlog_flood"
	FaultRetryStorm      FaultType = "retry_storm"
)

// FaultSpec defines a fault injection specification.
type FaultSpec struct {
	ID          string            `json:"id"`
	Type        FaultType         `json:"type"`
	Target      string            `json:"target"` // queue ID, worker pool, or adapter
	Duration    time.Duration     `json:"duration"`
	Intensity   float64           `json:"intensity"` // 0.0-1.0
	Parameters  map[string]string `json:"parameters,omitempty"`
	Scheduled   bool              `json:"scheduled"`
	ScheduleAt  time.Time         `json:"schedule_at,omitempty"`
}

// FaultExecution tracks a running fault injection.
type FaultExecution struct {
	ID        string    `json:"id"`
	Spec      FaultSpec `json:"spec"`
	Status    string    `json:"status"` // "pending", "active", "completed", "aborted"
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`
	Error     string    `json:"error,omitempty"`
}

// InjectionEngine manages fault injection experiments.
type InjectionEngine struct {
	mu         sync.RWMutex
	executions map[string]*FaultExecution
	active     map[string]context.CancelFunc
}

// NewInjectionEngine creates a fault injection engine.
func NewInjectionEngine() *InjectionEngine {
	return &InjectionEngine{
		executions: make(map[string]*FaultExecution),
		active:     make(map[string]context.CancelFunc),
	}
}

// Inject starts a fault injection experiment.
func (ie *InjectionEngine) Inject(ctx context.Context, spec FaultSpec) (*FaultExecution, error) {
	if spec.ID == "" {
		spec.ID = fmt.Sprintf("fault-%d", time.Now().UnixNano()%100000)
	}
	if spec.Duration <= 0 {
		spec.Duration = 30 * time.Second
	}
	if spec.Intensity <= 0 || spec.Intensity > 1.0 {
		spec.Intensity = 0.5
	}

	// Validate fault type
	switch spec.Type {
	case FaultQueueDelay, FaultWorkerCrash, FaultRedisPartition,
		FaultMessageCorrupt, FaultBacklogFlood, FaultRetryStorm:
		// valid
	default:
		return nil, fmt.Errorf("chaos: unknown fault type %q", spec.Type)
	}

	exec := &FaultExecution{
		ID:        spec.ID,
		Spec:      spec,
		Status:    "active",
		StartedAt: time.Now().UTC(),
	}

	ie.mu.Lock()
	ie.executions[spec.ID] = exec
	faultCtx, cancel := context.WithTimeout(ctx, spec.Duration)
	ie.active[spec.ID] = cancel
	ie.mu.Unlock()

	go ie.runFault(faultCtx, exec)

	slog.Info("chaos: fault injected",
		"id", spec.ID,
		"type", spec.Type,
		"target", spec.Target,
		"duration", spec.Duration,
		"intensity", spec.Intensity,
	)

	return exec, nil
}

func (ie *InjectionEngine) runFault(ctx context.Context, exec *FaultExecution) {
	defer func() {
		ie.mu.Lock()
		exec.Status = "completed"
		exec.EndedAt = time.Now().UTC()
		delete(ie.active, exec.ID)
		ie.mu.Unlock()

		slog.Info("chaos: fault completed", "id", exec.ID, "type", exec.Spec.Type)
	}()

	// Simulate fault effects based on type
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Each tick simulates the fault effect at the given intensity
			if rand.Float64() < exec.Spec.Intensity {
				slog.Debug("chaos: fault effect triggered",
					"id", exec.ID,
					"type", exec.Spec.Type,
					"target", exec.Spec.Target,
				)
			}
		}
	}
}

// Abort stops a running fault injection.
func (ie *InjectionEngine) Abort(faultID string) error {
	ie.mu.Lock()
	defer ie.mu.Unlock()

	cancel, ok := ie.active[faultID]
	if !ok {
		return fmt.Errorf("chaos: no active fault %q", faultID)
	}
	cancel()

	if exec, ok := ie.executions[faultID]; ok {
		exec.Status = "aborted"
		exec.EndedAt = time.Now().UTC()
	}
	delete(ie.active, faultID)
	return nil
}

// ListExecutions returns all fault executions.
func (ie *InjectionEngine) ListExecutions() []FaultExecution {
	ie.mu.RLock()
	defer ie.mu.RUnlock()
	result := make([]FaultExecution, 0, len(ie.executions))
	for _, e := range ie.executions {
		result = append(result, *e)
	}
	return result
}

// GetExecution returns a specific execution by ID.
func (ie *InjectionEngine) GetExecution(id string) (*FaultExecution, bool) {
	ie.mu.RLock()
	defer ie.mu.RUnlock()
	e, ok := ie.executions[id]
	if !ok {
		return nil, false
	}
	cp := *e
	return &cp, true
}

// ActiveCount returns the number of currently active faults.
func (ie *InjectionEngine) ActiveCount() int {
	ie.mu.RLock()
	defer ie.mu.RUnlock()
	return len(ie.active)
}
