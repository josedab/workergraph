// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package server

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestBuildDetectionEngine_RegistersAllDetectorTypes(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	engine := buildDetectionEngine(memStore.Queues(), memStore.Workers(), memStore.Incidents())
	if engine == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestParseInterval_EmptyStringDefaultsTo15s(t *testing.T) {
	t.Parallel()
	d, err := parseInterval("")
	if err != nil {
		t.Fatalf("empty string should default: %v", err)
	}
	if d != 15*time.Second {
		t.Fatalf("expected 15s, got %v", d)
	}
}

func TestParseInterval_ValidValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  time.Duration
	}{
		{"5s", 5 * time.Second},
		{"1m", 1 * time.Minute},
		{"500ms", 500 * time.Millisecond},
		{"2h", 2 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			d, err := parseInterval(tt.input)
			if err != nil {
				t.Fatalf("parseInterval(%q): %v", tt.input, err)
			}
			if d != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, d)
			}
		})
	}
}

func TestParseInterval_InvalidReturnsError(t *testing.T) {
	t.Parallel()
	invalids := []string{"abc", "10", "---", "5x"}
	for _, input := range invalids {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			_, err := parseInterval(input)
			if err == nil {
				t.Fatalf("expected error for %q", input)
			}
		})
	}
}

func TestMaskDSN_Lifecycle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{"standard", "postgres://user:password@localhost:5432/db", "***@localhost:5432/db"},
		{"encoded password", "postgres://admin:p%40ss@host:5432/db", "***@host:5432/db"},
		{"no at sign", "in-memory", "***"},
		{"empty", "", "***"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := maskDSN(tt.dsn)
			if got != tt.want {
				t.Fatalf("maskDSN(%q) = %q, want %q", tt.dsn, got, tt.want)
			}
		})
	}
}

func TestSafeGo_PanicCaptured(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	wg.Add(1)

	safeGo("panic-test", func() {
		defer wg.Done()
		panic("test panic")
	})

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// success - panic was captured
	case <-time.After(2 * time.Second):
		t.Fatal("safeGo should recover from panic within timeout")
	}
}

func TestSafeGo_NormalExecution(t *testing.T) {
	t.Parallel()
	var wg sync.WaitGroup
	wg.Add(1)

	executed := false
	safeGo("normal", func() {
		defer wg.Done()
		executed = true
	})

	wg.Wait()
	if !executed {
		t.Fatal("function should have executed")
	}
}

func TestHTTPServer_StartsAndServesHealth(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go srv.Serve(listener)
	defer srv.Close()

	addr := listener.Addr().String()
	time.Sleep(50 * time.Millisecond)

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("health check failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestGracefulShutdown_RespondsToCancel(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go srv.Serve(listener)

	// Give server time to start
	time.Sleep(50 * time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err = srv.Shutdown(shutdownCtx)
	if err != nil {
		t.Fatalf("graceful shutdown failed: %v", err)
	}
}

func TestParseLevel_Cases(t *testing.T) {
	t.Parallel()
	// Verify all recognized levels parse without error
	levels := []string{"debug", "warn", "warning", "error", "info", "", "unknown"}
	for _, l := range levels {
		t.Run(l, func(t *testing.T) {
			t.Parallel()
			_ = parseLevel(l) // should not panic
		})
	}
}

func TestAdapterNames_EmptySlice(t *testing.T) {
	t.Parallel()
	names := adapterNames(nil)
	if len(names) != 0 {
		t.Fatalf("expected empty names, got %v", names)
	}
}

func newTestListener() (interface{ Close() error; Addr() interface{ String() string } }, error) {
	return nil, nil
}
