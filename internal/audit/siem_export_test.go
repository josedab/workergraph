// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package audit

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store/memory"
)

func TestNewSIEMExporter_Defaults(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		provider SIEMProvider
	}{
		{"splunk", SIEMSplunkHEC},
		{"elastic", SIEMElastic},
		{"generic", SIEMGenericHTTP},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			se := NewSIEMExporter(SIEMConfig{Provider: tt.provider, Enabled: true})
			if se.cfg.BatchSize != 100 {
				t.Fatalf("expected default batch size 100, got %d", se.cfg.BatchSize)
			}
			if se.cfg.FlushInterval != 30*time.Second {
				t.Fatalf("expected default flush interval 30s, got %v", se.cfg.FlushInterval)
			}
			if se.cfg.Source != "workergraph" {
				t.Fatalf("expected default source workergraph, got %s", se.cfg.Source)
			}
		})
	}
}

func TestExport_BuffersEntries(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{Enabled: true, BatchSize: 10})

	entries := []domain.AuditEntry{
		{ID: "a1", Action: "policy.created"},
		{ID: "a2", Action: "policy.updated"},
	}
	se.Export(entries)

	se.mu.Lock()
	count := len(se.buffer)
	se.mu.Unlock()
	if count != 2 {
		t.Fatalf("expected 2 buffered entries, got %d", count)
	}
}

func TestExport_DisabledNoOp(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{Enabled: false})
	se.Export([]domain.AuditEntry{{ID: "a1"}})

	se.mu.Lock()
	count := len(se.buffer)
	se.mu.Unlock()
	if count != 0 {
		t.Fatalf("expected 0 buffered entries when disabled, got %d", count)
	}
}

func TestExport_EmptySliceNoOp(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{Enabled: true})
	se.Export(nil)
	se.Export([]domain.AuditEntry{})

	se.mu.Lock()
	count := len(se.buffer)
	se.mu.Unlock()
	if count != 0 {
		t.Fatalf("expected 0 buffered entries, got %d", count)
	}
}

func TestFlush_EmptyBuffer(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{Enabled: true})
	if err := se.Flush(context.Background()); err != nil {
		t.Fatalf("flush of empty buffer should succeed: %v", err)
	}
}

func TestFlushToSplunk_CorrectAuthHeader(t *testing.T) {
	t.Parallel()
	var gotAuth string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMSplunkHEC,
		Endpoint: srv.URL,
		Token:    "my-splunk-token",
		Index:    "main",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{
		{ID: "a1", Action: "test", WorkspaceID: "ws1", CreatedAt: time.Now()},
	})

	if err := se.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	expected := "Splunk my-splunk-token"
	if gotAuth != expected {
		t.Fatalf("expected Authorization %q, got %q", expected, gotAuth)
	}
	if len(gotBody) == 0 {
		t.Fatal("expected non-empty body")
	}
	// Verify Splunk HEC event format
	if !strings.Contains(string(gotBody), `"source"`) {
		t.Fatalf("body should contain Splunk HEC format with source field")
	}
}

func TestFlushToElastic_BulkAPIFormat(t *testing.T) {
	t.Parallel()
	var gotBody []byte
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMElastic,
		Endpoint: srv.URL,
		Token:    "elastic-token",
		Index:    "my-index",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{
		{ID: "a1", Action: "test", CreatedAt: time.Now()},
	})

	if err := se.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	if gotAuth != "Bearer elastic-token" {
		t.Fatalf("expected Bearer auth, got %q", gotAuth)
	}

	// Elasticsearch bulk format: action line then document line
	lines := strings.Split(strings.TrimSpace(string(gotBody)), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 lines (bulk format), got %d", len(lines))
	}
	if !strings.Contains(lines[0], `"index"`) {
		t.Fatalf("first line should be index action, got: %s", lines[0])
	}
	if !strings.Contains(lines[0], `"my-index"`) {
		t.Fatalf("index name should be in action line, got: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"@timestamp"`) {
		t.Fatalf("second line should contain @timestamp, got: %s", lines[1])
	}
}

func TestFlushToGenericHTTP(t *testing.T) {
	t.Parallel()
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMGenericHTTP,
		Endpoint: srv.URL,
		Token:    "generic-token",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{
		{ID: "a1", Action: "test", CreatedAt: time.Now()},
	})

	if err := se.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("response should be valid JSON: %v", err)
	}
	if _, ok := payload["entries"]; !ok {
		t.Fatal("generic payload should contain entries field")
	}
}

func TestDoPost_HTTP4xxError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMSplunkHEC,
		Endpoint: srv.URL,
		Token:    "token",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
	err := se.Flush(context.Background())
	if err == nil {
		t.Fatal("expected error on 400 response")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Fatalf("error should mention status code, got: %v", err)
	}

	stats := se.Stats()
	if stats.TotalErrors != 1 {
		t.Fatalf("expected 1 error in stats, got %d", stats.TotalErrors)
	}
}

func TestDoPost_HTTP5xxError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMGenericHTTP,
		Endpoint: srv.URL,
		Token:    "token",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
	err := se.Flush(context.Background())
	if err == nil {
		t.Fatal("expected error on 500 response")
	}
}

func TestDoPost_ConnectionError(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMGenericHTTP,
		Endpoint: "http://127.0.0.1:1", // unreachable
		Token:    "token",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
	err := se.Flush(context.Background())
	if err == nil {
		t.Fatal("expected connection error")
	}
}

func TestFlush_StatsOnSuccess(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMGenericHTTP,
		Endpoint: srv.URL,
		Token:    "token",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{
		{ID: "a1", CreatedAt: time.Now()},
		{ID: "a2", CreatedAt: time.Now()},
	})

	if err := se.Flush(context.Background()); err != nil {
		t.Fatalf("flush failed: %v", err)
	}

	stats := se.Stats()
	if stats.TotalExported != 2 {
		t.Fatalf("expected 2 exported, got %d", stats.TotalExported)
	}
	if stats.LastExportAt.IsZero() {
		t.Fatal("LastExportAt should be set")
	}
}

func TestFlush_UnknownProvider(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{
		Provider: "unknown",
		Endpoint: "http://example.com",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
	err := se.Flush(context.Background())
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestAuthTokenNotLeakedInError(t *testing.T) {
	t.Parallel()
	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMSplunkHEC,
		Endpoint: "http://127.0.0.1:1", // unreachable
		Token:    "super-secret-token-12345",
		Enabled:  true,
	})

	se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
	err := se.Flush(context.Background())
	if err != nil && strings.Contains(err.Error(), "super-secret-token-12345") {
		t.Fatal("auth token should not be leaked in error messages")
	}
}

// --- EvidenceCollector tests ---

func TestEvidenceCollector_SOC2(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	auditStore := memStore.Audit()
	ctx := context.Background()

	auditStore.AppendAuditEntry(ctx, domain.AuditEntry{
		ID: "a1", Action: "policy.created", TargetType: "policy",
	})

	ec := NewEvidenceCollector(auditStore, FrameworkSOC2)
	evidence, err := ec.CollectEvidence(ctx)
	if err != nil {
		t.Fatalf("CollectEvidence failed: %v", err)
	}
	if len(evidence) == 0 {
		t.Fatal("expected SOC2 evidence entries")
	}

	// CC6.1 should pass (policy.created exists)
	found := false
	for _, e := range evidence {
		if e.ControlID == "CC6.1" {
			found = true
			if e.Status != "pass" {
				t.Fatalf("CC6.1 should pass with policy.created entries, got %s", e.Status)
			}
		}
	}
	if !found {
		t.Fatal("expected CC6.1 control")
	}
}

func TestEvidenceCollector_HIPAA(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	auditStore := memStore.Audit()
	ctx := context.Background()

	auditStore.AppendAuditEntry(ctx, domain.AuditEntry{
		ID: "a1", Action: "login.success",
	})

	ec := NewEvidenceCollector(auditStore, FrameworkHIPAA)
	evidence, err := ec.CollectEvidence(ctx)
	if err != nil {
		t.Fatalf("CollectEvidence failed: %v", err)
	}
	if len(evidence) == 0 {
		t.Fatal("expected HIPAA evidence entries")
	}

	// 164.312(b) matches any audit entry
	for _, e := range evidence {
		if e.ControlID == "164.312(b)" && e.Status != "pass" {
			t.Fatalf("164.312(b) should pass with any audit entry, got %s", e.Status)
		}
	}
}

func TestEvidenceCollector_PCI(t *testing.T) {
	t.Parallel()
	memStore := memory.NewStore()
	auditStore := memStore.Audit()
	ctx := context.Background()

	ec := NewEvidenceCollector(auditStore, FrameworkPCI)
	evidence, err := ec.CollectEvidence(ctx)
	if err != nil {
		t.Fatalf("CollectEvidence failed: %v", err)
	}

	// With no entries, 10.2 should fail
	for _, e := range evidence {
		if e.ControlID == "10.2" && e.Status != "fail" {
			t.Fatalf("10.2 should fail with no audit entries, got %s", e.Status)
		}
		if e.ControlID == "10.5" && e.Status != "na" {
			t.Fatalf("10.5 should be na with no matching entries, got %s", e.Status)
		}
	}
}

func TestFlush_ConcurrentExportAndFlush(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	se := NewSIEMExporter(SIEMConfig{
		Provider: SIEMGenericHTTP,
		Endpoint: srv.URL,
		Token:    "token",
		Enabled:  true,
	})

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			se.Export([]domain.AuditEntry{{ID: "a1", CreatedAt: time.Now()}})
		}()
		go func() {
			defer wg.Done()
			_ = se.Flush(context.Background())
		}()
	}
	wg.Wait()
}
