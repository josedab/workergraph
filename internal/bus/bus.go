package bus

import (
	"sync"

	"github.com/workergraph/workergraph/internal/domain"
)

type EventBus struct {
	mu         sync.RWMutex
	bufferSize int
	closed     bool
	subs       []chan domain.Envelope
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
