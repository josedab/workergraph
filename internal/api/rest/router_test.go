// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"testing"

	"github.com/workergraph/workergraph/internal/api/rest"
)

func TestRouterConfig_ZeroValue(t *testing.T) {
	t.Parallel()
	var cfg rest.RouterConfig
	if cfg.AuthEnabled {
		t.Error("expected AuthEnabled to default to false")
	}
	if cfg.RateLimit != 0 {
		t.Error("expected RateLimit to default to 0")
	}
	if cfg.APIKey != "" {
		t.Error("expected APIKey to default to empty")
	}
	if cfg.CORSOrigins != nil {
		t.Error("expected CORSOrigins to default to nil")
	}
}
