// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	sidekiqadapter "github.com/workergraph/workergraph/internal/adapter/sidekiq"
)

func main() {
	redisAddr := flag.String("redis-addr", "localhost:6379", "Redis address")
	namespace := flag.String("namespace", "default", "Sidekiq namespace")
	pollInterval := flag.String("poll-interval", "15s", "poll interval")
	workspaceID := flag.String("workspace-id", "demo-sidekiq", "workspace ID")
	serverURL := flag.String("server-url", "", "server URL for forwarding (currently unused)")
	flag.Parse()

	interval, err := time.ParseDuration(*pollInterval)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid poll interval: %v\n", err)
		os.Exit(1)
	}
	adapter := sidekiqadapter.New(sidekiqadapter.Config{RedisAddr: *redisAddr, Namespace: *namespace, PollInterval: interval, WorkspaceID: *workspaceID})
	envelopes, err := adapter.Poll(context.Background(), time.Time{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "poll failed: %v\n", err)
		os.Exit(1)
	}
	if *serverURL != "" {
		fmt.Fprintf(os.Stderr, "server forwarding not implemented yet, printing envelopes instead (%s)\n", *serverURL)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(envelopes); err != nil {
		fmt.Fprintf(os.Stderr, "encode failed: %v\n", err)
		os.Exit(1)
	}
}
