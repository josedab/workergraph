package bus

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/workergraph/workergraph/internal/domain"
)

type EventBus struct {
	mu         sync.RWMutex
	bufferSize int
	closed     bool
	subs       []chan domain.Envelope
	dropped    atomic.Int64
}

func New(bufferSize int) *EventBus {
	if bufferSize <= 0 {
		bufferSize = 1
	}
	return &EventBus{bufferSize: bufferSize, subs: make([]chan domain.Envelope, 0)}
}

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
