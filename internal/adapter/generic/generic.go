// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package generic implements an HTTP-based adapter that accepts pre-normalized envelopes.
package generic

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

// Config holds the settings for the generic webhook adapter.
type Config struct {
	ListenAddr    string `yaml:"listen_addr" json:"listen_addr"`
	WorkspaceID   string `yaml:"workspace_id" json:"workspace_id"`
	WebhookSecret string `yaml:"webhook_secret" json:"webhook_secret"`
}

// GenericAdapter accepts webhook payloads over HTTP and buffers them as envelopes.
type GenericAdapter struct {
	cfg    Config
	mu     sync.Mutex
	buffer []domain.Envelope
	notify chan struct{}
}

// maxBufferSize caps the in-memory webhook buffer to prevent unbounded growth.
const maxBufferSize = 10000

// maxBatchSize limits the number of envelopes accepted in a single ingest request.
const maxBatchSize = 500

// New creates a new GenericAdapter with the given configuration.
func New(cfg Config) *GenericAdapter {
	return &GenericAdapter{
		cfg:    cfg,
		notify: make(chan struct{}, 1),
	}
}

func (a *GenericAdapter) Name() string {
	return "generic"
}

func (a *GenericAdapter) Kind() string {
	return "generic"
}

func (a *GenericAdapter) Ingest(envelope domain.Envelope) {
	normalized := envelope
	if normalized.EventID == "" {
		normalized.EventID = nextEventID("generic")
	}
	if normalized.WorkspaceID == "" {
		normalized.WorkspaceID = a.workspaceID()
	}
	if normalized.OccurredAt.IsZero() {
		normalized.OccurredAt = time.Now().UTC()
	}
	if normalized.Source.Technology == "" {
		normalized.Source.Technology = domain.TechnologyGeneric
	}
	if normalized.Source.AdapterVersion == "" {
		normalized.Source.AdapterVersion = "push/v1"
	}
	if normalized.Source.Cluster == "" {
		normalized.Source.Cluster = "webhook-ingest"
	}

	a.mu.Lock()
	a.buffer = append(a.buffer, normalized)
	if len(a.buffer) > maxBufferSize {
		a.buffer = a.buffer[len(a.buffer)-maxBufferSize:]
	}
	a.mu.Unlock()

	select {
	case a.notify <- struct{}{}:
	default:
	}
}

func (a *GenericAdapter) Poll(ctx context.Context, since time.Time) ([]domain.Envelope, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if len(a.buffer) == 0 {
		return nil, nil
	}

	events := make([]domain.Envelope, len(a.buffer))
	copy(events, a.buffer)
	a.buffer = a.buffer[:0]

	return events, nil
}

func (a *GenericAdapter) Stream(ctx context.Context, sink chan<- domain.Envelope) (<-chan struct{}, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		flush := func() bool {
			events, err := a.Poll(ctx, time.Time{})
			if err != nil {
				return false
			}

			for _, event := range events {
				select {
				case <-ctx.Done():
					return false
				case sink <- event:
				}
			}

			return true
		}

		if !flush() {
			return
		}

		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-a.notify:
				if !flush() {
					return
				}
			case <-ticker.C:
				if !flush() {
					return
				}
			}
		}
	}()

	return done, nil
}

func (a *GenericAdapter) Health(ctx context.Context) (adapter.HealthStatus, error) {
	select {
	case <-ctx.Done():
		return adapter.HealthStatus{}, ctx.Err()
	default:
	}

	return adapter.HealthStatus{
		Healthy:     true,
		Message:     fmt.Sprintf("generic webhook adapter ready on %s", a.listenAddr()),
		LastCheckAt: time.Now().UTC(),
	}, nil
}

func (a *GenericAdapter) ListenAndServe(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.Handle("/ingest", a)
	mux.Handle("/healthz", a)

	server := &http.Server{
		Addr:              a.listenAddr(),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("HTTP server shutdown error", "error", err)
		}
	}()

	err := server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

func (a *GenericAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/healthz":
		status, err := a.Health(r.Context())
		if err != nil {
			http.Error(w, `{"error":"service unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(status); err != nil {
			slog.Error("failed to encode response", "error", err)
		}
		return
	case r.Method != http.MethodPost:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ct := r.Header.Get("Content-Type")
	if ct == "" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "application/json") {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	if a.cfg.WebhookSecret != "" {
		signature := r.Header.Get("X-Signature-256")
		if !verifyHMAC([]byte(a.cfg.WebhookSecret), payload, signature) {
			http.Error(w, "invalid webhook signature", http.StatusForbidden)
			return
		}
	}

	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		http.Error(w, "empty request body", http.StatusBadRequest)
		return
	}

	var envelopes []domain.Envelope
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(payload, &envelopes); err != nil {
			http.Error(w, "invalid envelope array", http.StatusBadRequest)
			return
		}
		if len(envelopes) > maxBatchSize {
			http.Error(w, fmt.Sprintf("batch size exceeds maximum of %d", maxBatchSize), http.StatusRequestEntityTooLarge)
			return
		}
	} else {
		var envelope domain.Envelope
		if err := json.Unmarshal(payload, &envelope); err != nil {
			http.Error(w, "invalid envelope payload", http.StatusBadRequest)
			return
		}
		envelopes = []domain.Envelope{envelope}
	}

	for _, envelope := range envelopes {
		a.Ingest(envelope)
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"accepted": len(envelopes),
	}); err != nil {
		slog.Error("failed to encode response", "error", err)
	}
}

func (a *GenericAdapter) workspaceID() string {
	if a.cfg.WorkspaceID == "" {
		return "default-workspace"
	}

	return a.cfg.WorkspaceID
}

func (a *GenericAdapter) listenAddr() string {
	if a.cfg.ListenAddr == "" {
		return ":8080"
	}

	return a.cfg.ListenAddr
}

func nextEventID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), hex.EncodeToString(b))
}

// verifyHMAC checks the HMAC-SHA256 signature of a payload.
// The expected header format is "sha256=<hex-digest>".
func verifyHMAC(secret, payload []byte, signature string) bool {
	if signature == "" {
		return false
	}
	sig := strings.TrimPrefix(signature, "sha256=")
	decoded, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(payload)
	return hmac.Equal(mac.Sum(nil), decoded)
}
