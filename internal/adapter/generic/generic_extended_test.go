// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package generic

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/workergraph/workergraph/internal/domain"
)

func TestVerifyHMAC_Valid(t *testing.T) {
	t.Parallel()
	secret := []byte("my-secret")
	payload := []byte(`{"event":"test"}`)
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !verifyHMAC(secret, payload, sig) {
		t.Fatal("expected valid HMAC")
	}
}

func TestVerifyHMAC_WrongSignature(t *testing.T) {
	t.Parallel()
	secret := []byte("my-secret")
	payload := []byte(`{"event":"test"}`)
	if verifyHMAC(secret, payload, "sha256=0000000000000000000000000000000000000000000000000000000000000000") {
		t.Fatal("expected invalid HMAC")
	}
}

func TestVerifyHMAC_EmptySignature(t *testing.T) {
	t.Parallel()
	if verifyHMAC([]byte("secret"), []byte("body"), "") {
		t.Fatal("expected false for empty signature")
	}
}

func TestVerifyHMAC_MalformedHex(t *testing.T) {
	t.Parallel()
	if verifyHMAC([]byte("secret"), []byte("body"), "sha256=notahexstring") {
		t.Fatal("expected false for malformed hex")
	}
}

func TestVerifyHMAC_MissingPrefix(t *testing.T) {
	t.Parallel()
	secret := []byte("secret")
	payload := []byte("body")
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	// No sha256= prefix - still works because TrimPrefix handles it
	sig := hex.EncodeToString(mac.Sum(nil))
	if !verifyHMAC(secret, payload, sig) {
		t.Fatal("expected valid even without prefix")
	}
}

func TestServeHTTP_WithWebhookSecret_ValidHMAC(t *testing.T) {
	t.Parallel()
	secret := "test-secret"
	a := New(Config{WorkspaceID: "ws", WebhookSecret: secret})

	payload := `{"event_type":"queue.snapshot","entity_type":"queue","entity_id":"q1"}`
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature-256", sig)
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d; body: %s", rec.Code, rec.Body.String())
	}
}

func TestServeHTTP_WithWebhookSecret_InvalidHMAC(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "ws", WebhookSecret: "secret"})

	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(`{"event_type":"test"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature-256", "sha256=badbadbadbad")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestServeHTTP_WithWebhookSecret_NoSignatureHeader(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "ws", WebhookSecret: "secret"})

	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(`{"event_type":"test"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestServeHTTP_BatchOverflow(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "ws"})

	// Create batch with 501 envelopes
	batch := make([]domain.Envelope, 501)
	for i := range batch {
		batch[i] = domain.Envelope{EntityID: fmt.Sprintf("q%d", i), EntityType: "queue"}
	}
	data, _ := json.Marshal(batch)

	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rec.Code)
	}
}

func TestWorkspaceID_Default(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.workspaceID() != "default-workspace" {
		t.Fatalf("expected default-workspace, got %s", a.workspaceID())
	}
}

func TestWorkspaceID_Custom(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "my-ws"})
	if a.workspaceID() != "my-ws" {
		t.Fatalf("expected my-ws, got %s", a.workspaceID())
	}
}

func TestListenAddr_Default(t *testing.T) {
	t.Parallel()
	a := New(Config{})
	if a.listenAddr() != ":8080" {
		t.Fatalf("expected :8080, got %s", a.listenAddr())
	}
}

func TestListenAddr_Custom(t *testing.T) {
	t.Parallel()
	a := New(Config{ListenAddr: ":9090"})
	if a.listenAddr() != ":9090" {
		t.Fatalf("expected :9090, got %s", a.listenAddr())
	}
}

func TestNextEventID_Uniqueness(t *testing.T) {
	t.Parallel()
	ids := make(map[string]bool, 100)
	for i := 0; i < 100; i++ {
		id := nextEventID("test")
		if ids[id] {
			t.Fatalf("duplicate event ID: %s", id)
		}
		ids[id] = true
	}
}

func TestStream_ContextCancellation(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "ws"})
	ctx, cancel := context.WithCancel(context.Background())
	sink := make(chan domain.Envelope, 100)

	a.Ingest(domain.Envelope{EntityType: "queue", EntityID: "q1"})
	_, err := a.Stream(ctx, sink)
	require.NoError(t, err)

	select {
	case e := <-sink:
		if e.EntityID != "q1" {
			t.Fatalf("unexpected entity: %s", e.EntityID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}

	cancel()
	time.Sleep(100 * time.Millisecond)
}

func TestStream_EnvelopeDelivery(t *testing.T) {
	t.Parallel()
	a := New(Config{WorkspaceID: "ws"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sink := make(chan domain.Envelope, 100)
	_, err := a.Stream(ctx, sink)
	require.NoError(t, err)

	// Ingest after stream starts
	a.Ingest(domain.Envelope{EntityType: "queue", EntityID: "q2"})

	select {
	case e := <-sink:
		if e.EntityID != "q2" {
			t.Fatalf("unexpected entity: %s", e.EntityID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
}
