// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package otel

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSplitTraceparent(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantLen  int
		wantPart string // expected parts[1] if applicable
	}{
		{"valid traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", 4, "4bf92f3577b34da6a3ce929d0e0e4736"},
		{"too few parts", "00-abc", 2, ""},
		{"empty string", "", 1, ""},
		{"single dash", "a-b", 2, ""},
		{"five parts", "00-aa-bb-cc-dd", 5, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			parts := splitTraceparent(tt.input)
			if len(parts) != tt.wantLen {
				t.Fatalf("splitTraceparent(%q) got %d parts, want %d: %v", tt.input, len(parts), tt.wantLen, parts)
			}
			if tt.wantPart != "" && parts[1] != tt.wantPart {
				t.Fatalf("parts[1] = %q, want %q", parts[1], tt.wantPart)
			}
		})
	}
}

func TestExtractTraceContext(t *testing.T) {
	t.Run("valid traceparent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		tc := ExtractTraceContext(req)
		if tc.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Fatalf("TraceID = %q, want %q", tc.TraceID, "4bf92f3577b34da6a3ce929d0e0e4736")
		}
		if tc.ParentID != "00f067aa0ba902b7" {
			t.Fatalf("ParentID = %q, want %q", tc.ParentID, "00f067aa0ba902b7")
		}
		if !tc.Sampled {
			t.Fatal("expected Sampled=true for flags=01")
		}
		if tc.SpanID == "" {
			t.Fatal("expected non-empty SpanID")
		}
	})

	t.Run("missing header generates new IDs", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		tc := ExtractTraceContext(req)
		if tc.TraceID == "" {
			t.Fatal("expected non-empty TraceID")
		}
		if tc.SpanID == "" {
			t.Fatal("expected non-empty SpanID")
		}
		if !tc.Sampled {
			t.Fatal("expected Sampled=true for fallback")
		}
	})

	t.Run("malformed traceparent fallback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Traceparent", "malformed-header")
		tc := ExtractTraceContext(req)
		if tc.TraceID == "" {
			t.Fatal("expected non-empty TraceID on fallback")
		}
	})

	t.Run("not sampled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Traceparent", "00-aaaa-bbbb-00")
		tc := ExtractTraceContext(req)
		if tc.Sampled {
			t.Fatal("expected Sampled=false for flags=00")
		}
	})
}

func TestInjectTraceContext(t *testing.T) {
	t.Run("sampled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		tc := TraceContext{TraceID: "aaa", SpanID: "bbb", Sampled: true}
		InjectTraceContext(req, tc)
		got := req.Header.Get("Traceparent")
		want := "00-aaa-bbb-01"
		if got != want {
			t.Fatalf("Traceparent = %q, want %q", got, want)
		}
	})

	t.Run("not sampled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		tc := TraceContext{TraceID: "aaa", SpanID: "bbb", Sampled: false}
		InjectTraceContext(req, tc)
		got := req.Header.Get("Traceparent")
		want := "00-aaa-bbb-00"
		if got != want {
			t.Fatalf("Traceparent = %q, want %q", got, want)
		}
	})
}

func TestTracePropagationMiddleware(t *testing.T) {
	tracer := NewTracer(Config{Enabled: true, ServiceName: "test"})
	var capturedTC TraceContext
	handler := TracePropagationMiddleware(tracer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tc, ok := TraceContextFromContext(r.Context())
		if ok {
			capturedTC = tc
		}
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("propagates trace context", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		if capturedTC.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Fatalf("TraceID = %q, want propagated value", capturedTC.TraceID)
		}
		tp := rec.Header().Get("Traceparent")
		if tp == "" {
			t.Fatal("expected Traceparent response header")
		}
	})

	t.Run("generates new trace without header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if capturedTC.TraceID == "" {
			t.Fatal("expected generated TraceID")
		}
	})
}

func TestWithTraceContextAndFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	tc := TraceContext{TraceID: "test-trace", SpanID: "test-span", Sampled: true}
	ctx := WithTraceContext(req.Context(), tc)

	extracted, ok := TraceContextFromContext(ctx)
	if !ok {
		t.Fatal("expected trace context in context")
	}
	if extracted.TraceID != "test-trace" {
		t.Fatalf("TraceID = %q, want %q", extracted.TraceID, "test-trace")
	}
}

func TestTraceContextFromContextMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	_, ok := TraceContextFromContext(req.Context())
	if ok {
		t.Fatal("expected no trace context in bare context")
	}
}
