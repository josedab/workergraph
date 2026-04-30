// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

func TestCreateKey(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name      string
		keyName   string
		role      domain.Role
		wantErr   bool
		errSubstr string
	}{
		{name: "valid viewer key", keyName: "test-key", role: domain.RoleViewer},
		{name: "valid admin key", keyName: "admin-key", role: domain.RoleAdmin},
		{name: "empty name", keyName: "", role: domain.RoleViewer, wantErr: true, errSubstr: "name is required"},
		{name: "invalid role", keyName: "key", role: domain.Role("hacker"), wantErr: true, errSubstr: "invalid role"},
		{name: "empty role", keyName: "key", role: domain.Role(""), wantErr: true, errSubstr: "invalid role"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := NewKeyStore()
			rawKey, key, err := store.CreateKey(ctx, tt.keyName, tt.role, "ws-1", "tester", time.Time{})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.errSubstr)
				}
				if !strings.Contains(err.Error(), tt.errSubstr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tt.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.HasPrefix(rawKey, "wg_") {
				t.Fatalf("raw key should start with 'wg_', got %q", rawKey)
			}
			if key.Name != tt.keyName {
				t.Fatalf("expected name %q, got %q", tt.keyName, key.Name)
			}
			if key.Role != tt.role {
				t.Fatalf("expected role %q, got %q", tt.role, key.Role)
			}
			if !strings.HasPrefix(key.ID, "key_") {
				t.Fatalf("key ID should start with 'key_', got %q", key.ID)
			}
			if key.KeyPrefix != rawKey[:8]+"..." {
				t.Fatalf("key prefix mismatch: got %q", key.KeyPrefix)
			}
		})
	}
}

func TestValidateKey(t *testing.T) {
	ctx := context.Background()
	store := NewKeyStore()

	rawKey, _, err := store.CreateKey(ctx, "valid-key", domain.RoleViewer, "ws-1", "tester", time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}

	expiredKey, _, err := store.CreateKey(ctx, "expired-key", domain.RoleViewer, "ws-1", "tester", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatalf("create expired key: %v", err)
	}

	revokedKey, revokedInfo, err := store.CreateKey(ctx, "revoked-key", domain.RoleViewer, "ws-1", "tester", time.Time{})
	if err != nil {
		t.Fatalf("create revoked key: %v", err)
	}
	if err := store.RevokeKey(ctx, revokedInfo.ID); err != nil {
		t.Fatalf("revoke key: %v", err)
	}

	tests := []struct {
		name      string
		rawKey    string
		wantErr   bool
		errSubstr string
	}{
		{name: "valid key", rawKey: rawKey},
		{name: "expired key", rawKey: expiredKey, wantErr: true, errSubstr: "expired"},
		{name: "revoked key", rawKey: revokedKey, wantErr: true, errSubstr: "revoked"},
		{name: "unknown key", rawKey: "wg_unknown", wantErr: true, errSubstr: "invalid API key"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			key, err := store.ValidateKey(ctx, tt.rawKey)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q", tt.errSubstr)
				}
				if !strings.Contains(err.Error(), tt.errSubstr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tt.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if key == nil {
				t.Fatal("expected non-nil key")
			}
		})
	}
}

func TestCheckPermission(t *testing.T) {
	tests := []struct {
		name   string
		role   domain.Role
		method string
		path   string
		want   bool
	}{
		{name: "viewer GET /v1/queues", role: domain.RoleViewer, method: "GET", path: "/v1/queues", want: true},
		{name: "viewer POST denied", role: domain.RoleViewer, method: "POST", path: "/v1/remediations/run", want: false},
		{name: "operator GET", role: domain.RoleOperator, method: "GET", path: "/v1/workers", want: true},
		{name: "operator POST remediation", role: domain.RoleOperator, method: "POST", path: "/v1/remediations/run", want: true},
		{name: "operator POST graph", role: domain.RoleOperator, method: "POST", path: "/v1/graph/query", want: true},
		{name: "admin GET", role: domain.RoleAdmin, method: "GET", path: "/v1/queues", want: true},
		{name: "admin POST", role: domain.RoleAdmin, method: "POST", path: "/v1/anything", want: true},
		{name: "admin DELETE", role: domain.RoleAdmin, method: "DELETE", path: "/v1/api-keys/x", want: true},
		{name: "unknown role", role: domain.Role("unknown"), method: "GET", path: "/v1/queues", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := CheckPermission(tt.role, tt.method, tt.path)
			if got != tt.want {
				t.Fatalf("CheckPermission(%q, %q, %q) = %v, want %v", tt.role, tt.method, tt.path, got, tt.want)
			}
		})
	}
}

func TestHashKeyDeterministic(t *testing.T) {
	input := "wg_test1234"
	h1 := hashKey(input)
	h2 := hashKey(input)
	if h1 != h2 {
		t.Fatalf("hashKey not deterministic: %q != %q", h1, h2)
	}
	expected := sha256.Sum256([]byte(input))
	if h1 != hex.EncodeToString(expected[:]) {
		t.Fatalf("hashKey mismatch")
	}
}

func TestGenerateKeyFormat(t *testing.T) {
	key, err := generateKey()
	if err != nil {
		t.Fatalf("generateKey: %v", err)
	}
	if !strings.HasPrefix(key, "wg_") {
		t.Fatalf("expected prefix 'wg_', got %q", key)
	}
	// wg_ + 64 hex chars = 67 total
	if len(key) != 67 {
		t.Fatalf("expected len 67, got %d", len(key))
	}
}

func TestConcurrentCreateAndValidate(t *testing.T) {
	ctx := context.Background()
	store := NewKeyStore()
	const goroutines = 20

	var wg sync.WaitGroup
	errCh := make(chan error, goroutines*2)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rawKey, _, err := store.CreateKey(ctx, "key", domain.RoleViewer, "ws", "test", time.Time{})
			if err != nil {
				errCh <- err
				return
			}
			if _, err := store.ValidateKey(ctx, rawKey); err != nil {
				errCh <- err
			}
		}(i)
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent error: %v", err)
	}

	keys := store.ListKeys(ctx)
	if len(keys) != goroutines {
		t.Fatalf("expected %d keys, got %d", goroutines, len(keys))
	}
}
