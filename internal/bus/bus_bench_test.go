// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package bus

import (
	"log/slog"
	"testing"

	"github.com/workergraph/workergraph/internal/domain"
)

func BenchmarkPublish_1Sub(b *testing.B) {
	slog.SetDefault(slog.New(slog.NewTextHandler(nopWriter{}, nil)))
	eb := New(8192)
	sub := eb.Subscribe()
	go func() {
		for range sub {
		}
	}()
	env := domain.Envelope{EventID: "bench-1", EntityType: "queue", EntityID: "q1"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eb.Publish(env)
	}
	b.StopTimer()
	eb.Close()
}

func BenchmarkPublish_10Sub(b *testing.B) {
	slog.SetDefault(slog.New(slog.NewTextHandler(nopWriter{}, nil)))
	eb := New(8192)
	for range 10 {
		sub := eb.Subscribe()
		go func() {
			for range sub {
			}
		}()
	}
	env := domain.Envelope{EventID: "bench-1", EntityType: "queue", EntityID: "q1"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eb.Publish(env)
	}
	b.StopTimer()
	eb.Close()
}

func BenchmarkSubscribe(b *testing.B) {
	eb := New(256)
	defer eb.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sub := eb.Subscribe()
		go func() {
			for range sub {
			}
		}()
	}
}

type nopWriter struct{}

func (nopWriter) Write(p []byte) (int, error) { return len(p), nil }
