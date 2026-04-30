// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package main

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

func TestVersionCommand(t *testing.T) {
	cmd := newVersionCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "WorkerGraph v") {
		t.Errorf("expected version header, got: %s", output)
	}
	if !strings.Contains(output, runtime.Version()) {
		t.Errorf("expected Go version in output, got: %s", output)
	}
}

func TestServeCommand_HasFlags(t *testing.T) {
	cmd := newServeCommand()
	if cmd.Use != "serve" {
		t.Errorf("expected use 'serve', got %s", cmd.Use)
	}
	if f := cmd.Flags().Lookup("config"); f == nil {
		t.Error("expected --config flag")
	}
	if f := cmd.Flags().Lookup("addr"); f == nil {
		t.Error("expected --addr flag")
	}
}

func TestQueryCommand_Structure(t *testing.T) {
	cmd := newQueryCommand()
	if cmd.Use != "query" {
		t.Errorf("expected use 'query', got %s", cmd.Use)
	}
	subCommands := cmd.Commands()
	names := make(map[string]bool)
	for _, sub := range subCommands {
		names[sub.Use] = true
	}
	for _, expected := range []string{"queues", "incidents", "workers"} {
		if !names[expected] {
			t.Errorf("expected subcommand %q", expected)
		}
	}
}

func TestMCPCommand_Exists(t *testing.T) {
	cmd := newMCPCommand()
	if cmd.Use != "mcp" {
		t.Errorf("expected use 'mcp', got %s", cmd.Use)
	}
}

func TestAdapterCommand_Structure(t *testing.T) {
	cmd := newAdapterCommand()
	if cmd.Use != "adapter" {
		t.Errorf("expected use 'adapter', got %s", cmd.Use)
	}
	subCommands := cmd.Commands()
	if len(subCommands) == 0 {
		t.Error("expected at least one subcommand")
	}
}
