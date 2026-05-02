// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory_test

import (
	"context"
	"testing"

	memory "github.com/workergraph/workergraph/internal/store/memory"
)

func TestIncidentStore_Placeholder(t *testing.T) {
	s := memory.NewStore()
	_ = s
	_ = context.Background()
	t.Log("placeholder: add tests for incident_store.go")
}
