// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package bus_test

import (
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/bus"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestEventBusPublishSubscribeAndClose(t *testing.T) {
	eventBus := bus.New(2)
	subA := eventBus.Subscribe()
	subB := eventBus.Subscribe()
	envelope := domain.Envelope{EventID: "evt-1", EntityType: "queue", EntityID: "queue-1"}

	eventBus.Publish(envelope)

	for name, ch := range map[string]<-chan domain.Envelope{"subA": subA, "subB": subB} {
		select {
		case got := <-ch:
			if got.EventID != envelope.EventID {
				t.Fatalf("%s received unexpected envelope: %+v", name, got)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("timed out waiting for %s", name)
		}
	}

	eventBus.Close()

	for name, ch := range map[string]<-chan domain.Envelope{"subA": subA, "subB": subB} {
		select {
		case _, ok := <-ch:
			if ok {
				t.Fatalf("expected %s to be closed", name)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("timed out waiting for %s to close", name)
		}
	}

	closedSubscription := eventBus.Subscribe()
	select {
	case _, ok := <-closedSubscription:
		if ok {
			t.Fatal("expected subscription created after Close to be closed")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for closed subscription")
	}
}
