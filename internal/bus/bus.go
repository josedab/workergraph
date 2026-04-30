// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package bus implements the in-process event bus for publishing and subscribing to domain events.
package bus

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/workergraph/workergraph/internal/domain"
)

// EventBus is an in-process publish/subscribe hub for domain event envelopes.
// It connects adapters (publishers) to normalizers (subscribers). All methods
// are safe for concurrent use. Publish fans out each envelope to every
// subscriber channel; if a channel buffer is full the event is dropped and
// counted (see Dropped). Calling Close drains all subscriber channels.
type EventBus struct {
	mu         sync.RWMutex
	bufferSize int
	closed     bool
	subs       []chan domain.Envelope
	dropped    atomic.Int64
}

// New creates an EventBus with the given per-subscriber channel buffer size.
// A bufferSize ≤ 0 is clamped to 1.
func New(bufferSize int) *EventBus {
	if bufferSize <= 0 {
		bufferSize = 1
	}
	return &EventBus{bufferSize: bufferSize, subs: make([]chan domain.Envelope, 0)}
}

// Publish sends an envelope to every active subscriber. If a subscriber's
// channel buffer is full the envelope is dropped and the drop counter is
// incremented. Publish is a no-op after Close.
func (b *EventBus) Publish(envelope domain.Envelope) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return
	}
	for _, sub := range b.subs {
		select {
		case sub <- envelope:
		default:
			total := b.dropped.Add(1)
			slog.Warn("event dropped: subscriber channel full",
				"dropped_total", total,
				"subscribers", len(b.subs),
				"buffer_size", b.bufferSize,
			)
		}
	}
}

// Subscribe returns a receive-only channel that delivers envelopes published
// after the subscription is created. The channel is closed when Close is
// called on the bus. Callers must drain the channel to avoid blocking other
// subscribers.
func (b *EventBus) Subscribe() <-chan domain.Envelope {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan domain.Envelope, b.bufferSize)
	if b.closed {
		close(ch)
		return ch
	}
	b.subs = append(b.subs, ch)
	return ch
}

// Close shuts down the bus: it closes every subscriber channel and prevents
// future Publish or Subscribe calls from having any effect. Close is
// idempotent.
func (b *EventBus) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for _, sub := range b.subs {
		close(sub)
	}
	b.subs = nil
}

// Dropped returns the total number of events dropped since creation.
func (b *EventBus) Dropped() int64 {
	return b.dropped.Load()
}
