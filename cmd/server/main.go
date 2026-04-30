// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package main implements the WorkerGraph API server entrypoint.
// It loads configuration from workergraph.yaml (or falls back to defaults)
// and starts the HTTP server with REST, GraphQL, and MCP endpoints.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/workergraph/workergraph/internal/config"
	internalserver "github.com/workergraph/workergraph/internal/server"
)

// main starts the WorkerGraph server. It parses the -config flag,
// loads the configuration, and runs the HTTP server.
func main() {
	configPath := flag.String("config", "workergraph.yaml", "path to configuration file")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	if err := internalserver.Run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "server exited with error: %v\n", err)
		os.Exit(1)
	}
}

// loadConfig reads configuration from the given path. If the file does not
// exist, it returns default configuration instead of an error.
func loadConfig(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err == nil {
		return cfg, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return config.Default(), nil
	}
	return nil, err
}
