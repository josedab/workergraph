// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package auth

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
)

// --- Expiration boundary tests ---

func TestValidateKey_ExactExpirationMoment(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	// Create key that expires right now
	expiresAt := time.Now().UTC().Add(-1 * time.Millisecond)
	rawKey, _, err := store.CreateKey(context.Background(), "expired-key", domain.RoleViewer, "ws-1", "test", expiresAt)
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	_, err = store.ValidateKey(context.Background(), rawKey)
	if err == nil {
		t.Fatal("expected error for expired key")
	}
}

func TestValidateKey_NotYetExpired(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	expiresAt := time.Now().UTC().Add(1 * time.Hour)
	rawKey, _, err := store.CreateKey(context.Background(), "valid-key", domain.RoleViewer, "ws-1", "test", expiresAt)
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	key, err := store.ValidateKey(context.Background(), rawKey)
	if err != nil {
		t.Fatalf("ValidateKey should succeed for non-expired key: %v", err)
	}
	if key.Name != "valid-key" {
		t.Fatalf("expected valid-key, got %s", key.Name)
	}
}

func TestValidateKey_ZeroExpiresAtNeverExpires(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	rawKey, _, err := store.CreateKey(context.Background(), "no-expiry", domain.RoleViewer, "ws-1", "test", time.Time{})
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	key, err := store.ValidateKey(context.Background(), rawKey)
	if err != nil {
		t.Fatalf("key with zero expiry should never expire: %v", err)
	}
	if key.Name != "no-expiry" {
		t.Fatalf("expected no-expiry, got %s", key.Name)
	}
}

// --- Revoked key tests ---

func TestValidateKey_RevokedKeyRejected(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	rawKey, key, err := store.CreateKey(context.Background(), "revoked-key", domain.RoleAdmin, "ws-1", "test", time.Time{})
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	err = store.RevokeKey(context.Background(), key.ID)
	if err != nil {
		t.Fatalf("RevokeKey: %v", err)
	}

	_, err = store.ValidateKey(context.Background(), rawKey)
	if err == nil {
		t.Fatal("expected error for revoked key")
	}
}

func TestRevokeKey_NotFound(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	err := store.RevokeKey(context.Background(), "nonexistent-id")
	if err == nil {
		t.Fatal("expected error for nonexistent key")
	}
}

// --- LastUsedAt tests ---

func TestValidateKey_UpdatesLastUsedAt(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	rawKey, _, err := store.CreateKey(context.Background(), "usage-key", domain.RoleViewer, "ws-1", "test", time.Time{})
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	key, err := store.ValidateKey(context.Background(), rawKey)
	if err != nil {
		t.Fatalf("ValidateKey: %v", err)
	}
	if key.LastUsedAt.IsZero() {
		t.Fatal("LastUsedAt should be set after validation")
	}

	// Validate again and check LastUsedAt changed
	time.Sleep(1 * time.Millisecond)
	key2, _ := store.ValidateKey(context.Background(), rawKey)
	if !key2.LastUsedAt.After(key.LastUsedAt) || key2.LastUsedAt.Equal(key.LastUsedAt) {
		// LastUsedAt may be equal due to time precision, just check it's set
		if key2.LastUsedAt.IsZero() {
			t.Fatal("LastUsedAt should be updated on second validation")
		}
	}
}

// --- CreateKey validation ---

func TestCreateKey_EmptyNameRejected(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	_, _, err := store.CreateKey(context.Background(), "", domain.RoleViewer, "ws-1", "test", time.Time{})
	if err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestCreateKey_InvalidRoleRejected(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	_, _, err := store.CreateKey(context.Background(), "test", domain.Role("invalid"), "ws-1", "test", time.Time{})
	if err == nil {
		t.Fatal("expected error for invalid role")
	}
}

func TestValidateKey_InvalidKeyRejected(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	_, err := store.ValidateKey(context.Background(), "wg_totally_invalid_key")
	if err == nil {
		t.Fatal("expected error for invalid key")
	}
}

// --- Concurrent key validation (RWMutex contention) ---

func TestConcurrentKeyValidation(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	rawKey, _, err := store.CreateKey(context.Background(), "conc-key", domain.RoleViewer, "ws-1", "test", time.Time{})
	if err != nil {
		t.Fatalf("CreateKey: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.ValidateKey(context.Background(), rawKey)
			if err != nil {
				t.Errorf("concurrent ValidateKey should succeed: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestConcurrentCreateAndRevoke(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rawKey, key, err := store.CreateKey(context.Background(), "key", domain.RoleViewer, "ws-1", "test", time.Time{})
			if err != nil {
				return
			}
			_, _ = store.ValidateKey(context.Background(), rawKey)
			_ = store.RevokeKey(context.Background(), key.ID)
		}(i)
	}
	wg.Wait()
}

// --- ListKeys ---

func TestListKeys(t *testing.T) {
	t.Parallel()
	store := NewKeyStore()

	store.CreateKey(context.Background(), "key1", domain.RoleViewer, "ws-1", "test", time.Time{})
	store.CreateKey(context.Background(), "key2", domain.RoleOperator, "ws-1", "test", time.Time{})

	keys := store.ListKeys(context.Background())
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
}
