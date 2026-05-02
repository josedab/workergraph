// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package main provides the WorkerGraph edge agent binary.
// The agent is a lightweight Go process that polls local queue infrastructure
// (Redis, etc.) and pushes envelopes to the WorkerGraph control plane over TLS.
//
// Usage:
//
//	workergraph-agent --control-plane https://api.workergraph.io --token agt_xxx --adapter sidekiq --redis localhost:6379
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
	celeryadapter "github.com/workergraph/workergraph/internal/adapter/celery"
	bullmqadapter "github.com/workergraph/workergraph/internal/adapter/bullmq"
	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
)

const agentVersion = "1.0.0"

func main() {
	controlPlane := flag.String("control-plane", envOr("WG_CONTROL_PLANE", "http://localhost:8080"), "Control plane URL")
	token := flag.String("token", envOr("WG_AGENT_TOKEN", ""), "Agent authentication token")
	adapterType := flag.String("adapter", envOr("WG_ADAPTER", "sidekiq"), "Adapter type (sidekiq, celery, bullmq)")
	redisAddr := flag.String("redis", envOr("WG_REDIS_ADDR", "localhost:6379"), "Redis address")
	redisPassword := flag.String("redis-password", envOr("WG_REDIS_PASSWORD", ""), "Redis password")
	redisTLS := flag.Bool("redis-tls", envOr("WG_REDIS_TLS", "") == "true", "Enable Redis TLS")
	workspace := flag.String("workspace", envOr("WG_WORKSPACE_ID", ""), "Workspace ID")
	pushInterval := flag.Duration("push-interval", 15*time.Second, "Interval between pushes to control plane")
	agentID := flag.String("agent-id", envOr("WG_AGENT_ID", ""), "Agent ID (auto-generated if empty)")
	flag.Parse()

	if *token == "" {
		fmt.Fprintln(os.Stderr, "error: --token or WG_AGENT_TOKEN is required")
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	hostname, _ := os.Hostname()
	if *agentID == "" {
		*agentID = fmt.Sprintf("agent-%s-%s", hostname, *adapterType)
	}

	slog.Info("workergraph-agent starting",
		"version", agentVersion,
		"agent_id", *agentID,
		"control_plane", *controlPlane,
		"adapter", *adapterType,
		"redis", *redisAddr,
		"push_interval", *pushInterval,
	)

	// Create adapter
	var a adapter.Adapter
	switch *adapterType {
	case "sidekiq":
		a = sidekiqadapter.New(sidekiqadapter.Config{
			RedisAddr:     *redisAddr,
			RedisPassword: *redisPassword,
			RedisTLS:      *redisTLS,
			WorkspaceID:   *workspace,
			PollInterval:  *pushInterval,
		})
	case "celery":
		a = celeryadapter.New(celeryadapter.Config{
			RedisAddr:     *redisAddr,
			RedisPassword: *redisPassword,
			RedisTLS:      *redisTLS,
			WorkspaceID:   *workspace,
			PollInterval:  *pushInterval,
		})
	case "bullmq":
		a = bullmqadapter.New(bullmqadapter.Config{
			RedisAddr:     *redisAddr,
			RedisPassword: *redisPassword,
			RedisTLS:      *redisTLS,
			WorkspaceID:   *workspace,
			PollInterval:  *pushInterval,
		})
	default:
		fmt.Fprintf(os.Stderr, "error: unsupported adapter %q\n", *adapterType)
		os.Exit(1)
	}

	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Register agent with control plane
	if err := registerAgent(ctx, httpClient, *controlPlane, *token, *agentID, hostname, *adapterType, *workspace); err != nil {
		slog.Warn("agent registration failed (will retry on heartbeat)", "error", err)
	} else {
		slog.Info("agent registered with control plane", "agent_id", *agentID)
	}

	var since time.Time
	ticker := time.NewTicker(*pushInterval)
	defer ticker.Stop()

	heartbeatTicker := time.NewTicker(30 * time.Second)
	defer heartbeatTicker.Stop()

	slog.Info("agent running, polling adapter and pushing to control plane")

	for {
		select {
		case <-ctx.Done():
			slog.Info("agent shutting down")
			return
		case <-heartbeatTicker.C:
			if err := sendHeartbeat(ctx, httpClient, *controlPlane, *token, *agentID, *adapterType); err != nil {
				slog.Warn("heartbeat failed", "error", err)
			}
		case <-ticker.C:
			envelopes, err := a.Poll(ctx, since)
			since = time.Now().UTC()
			if err != nil {
				slog.Error("poll failed", "adapter", *adapterType, "error", err)
				continue
			}
			if len(envelopes) == 0 {
				continue
			}

			if err := pushEnvelopes(ctx, httpClient, *controlPlane, *token, hostname, *adapterType, envelopes); err != nil {
				slog.Error("push failed", "error", err, "envelopes", len(envelopes))
			} else {
				slog.Info("pushed envelopes", "count", len(envelopes))
			}
		}
	}
}

func pushEnvelopes(ctx context.Context, client *http.Client, controlPlane, token, hostname, adapterName string, envelopes []domain.Envelope) error {
	payload := map[string]interface{}{
		"agent_token": token,
		"version":     agentVersion,
		"envelopes":   envelopes,
		"metadata": map[string]interface{}{
			"hostname":     hostname,
			"adapter_name": adapterName,
			"queue_count":  countEntities(envelopes, "queue"),
			"worker_count": countEntities(envelopes, "worker"),
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("agent: marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlPlane+"/v1/agent/push", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("agent: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "workergraph-agent/"+agentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("agent: push: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("agent: control plane returned %d", resp.StatusCode)
	}
	return nil
}

func countEntities(envelopes []domain.Envelope, entityType string) int {
	seen := make(map[string]struct{})
	for _, e := range envelopes {
		if e.EntityType == entityType {
			seen[e.EntityID] = struct{}{}
		}
	}
	return len(seen)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func registerAgent(ctx context.Context, client *http.Client, controlPlane, token, agentID, hostname, adapterName, workspaceID string) error {
	payload := map[string]interface{}{
		"agent_id":     agentID,
		"version":      agentVersion,
		"hostname":     hostname,
		"adapter":      adapterName,
		"workspace_id": workspaceID,
		"capabilities": []string{"poll", "push"},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("agent: marshal registration: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlPlane+"/v1/agents/register", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("agent: create registration request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "workergraph-agent/"+agentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("agent: registration request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("agent: registration returned %d", resp.StatusCode)
	}
	return nil
}

func sendHeartbeat(ctx context.Context, client *http.Client, controlPlane, token, agentID, adapterName string) error {
	payload := map[string]interface{}{
		"agent_id": agentID,
		"version":  agentVersion,
		"adapter":  adapterName,
		"status":   "healthy",
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("agent: marshal heartbeat: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, controlPlane+"/v1/agents/heartbeat", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("agent: create heartbeat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "workergraph-agent/"+agentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("agent: heartbeat request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("agent: heartbeat returned %d", resp.StatusCode)
	}
	return nil
}
