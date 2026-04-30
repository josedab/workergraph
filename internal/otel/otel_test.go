// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"context"
	"errors"
	"testing"
)

func TestTracer_Disabled(t *testing.T) {
	tracer := NewTracer(Config{Enabled: false})
	ctx, span := tracer.StartSpan(context.Background(), "test.op")
	span.End()
	if ctx == nil {
		t.Fatal("context should not be nil")
	}
}

func TestTracer_Enabled(t *testing.T) {
	tracer := NewTracer(Config{Enabled: true, ServiceName: "test"})
	ctx, span := tracer.StartSpan(context.Background(), "test.op", "key", "value")
	span.SetAttr("extra", "data")
	span.End()
	if ctx == nil {
		t.Fatal("context should not be nil")
	}
}

func TestSpanHandle_SetError(t *testing.T) {
	tracer := NewTracer(Config{Enabled: true})
	_, span := tracer.StartSpan(context.Background(), "err.op")
	span.SetError(errors.New("test error"))
	span.End()
	if span.span.Status != "error" {
		t.Errorf("expected error status, got %s", span.span.Status)
	}
}

func TestMetricsEmitter(t *testing.T) {
	tracer := NewTracer(Config{Enabled: true})
	emitter := NewMetricsEmitter(tracer)
	emitter.Record("queue.depth", 42, map[string]string{"queue": "test"})
	emitter.Flush()
}

func TestSpanHandle_Noop(t *testing.T) {
	h := &SpanHandle{noop: true}
	h.End()
	h.SetError(errors.New("should not panic"))
	h.SetAttr("key", "value")
}
