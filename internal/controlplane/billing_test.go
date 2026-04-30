// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateCheckoutSession_MockWhenNoStripeKey(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{}, cp)

	url, err := bm.CreateCheckoutSession(context.Background(), "ws-1", "pro", "https://ok", "https://cancel")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(url, "mock_session_ws-1_pro_") {
		t.Errorf("expected mock session URL, got %q", url)
	}
}

func TestCreateCheckoutSession_ValidatesPlanExists(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{SecretKey: "sk_test"}, cp)

	// "pro" plan exists
	url, err := bm.CreateCheckoutSession(context.Background(), "ws-1", "pro", "https://ok", "https://cancel")
	// Since SecretKey is set, it will try to call Stripe API and fail.
	// The important thing is it doesn't fail with "plan not found".
	if err != nil && strings.Contains(err.Error(), "plan") {
		t.Fatalf("pro plan should exist, got: %v", err)
	}
	_ = url
}

func TestCreateCheckoutSession_ErrorOnUnknownPlan(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{SecretKey: "sk_test"}, cp)

	_, err := bm.CreateCheckoutSession(context.Background(), "ws-1", "nonexistent", "https://ok", "https://cancel")
	if err == nil {
		t.Fatal("expected error for unknown plan")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' error, got %v", err)
	}
}

func TestHandleWebhook_OnlyAcceptsPost(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{}, cp)
	handler := bm.HandleWebhook()

	req := httptest.NewRequest(http.MethodGet, "/webhook", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

func TestHandleWebhook_ParsesCheckoutCompleted(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{}, cp)
	handler := bm.HandleWebhook()

	body := `{"type":"checkout.session.completed","data":{"object":{}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["received"] != true {
		t.Errorf("expected received=true, got %v", resp)
	}
}

func TestHandleWebhook_RejectsMalformedJSON(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	bm := NewBillingManager(StripeConfig{}, cp)
	handler := bm.HandleWebhook()

	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader("{not valid json"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestUpgradeSubscription_UpdatesActive(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	sub, err := cp.CreateSubscription("ws-1", "free")
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}
	if sub.PlanID != "free" {
		t.Fatalf("expected free plan, got %s", sub.PlanID)
	}

	err = cp.UpgradeSubscription("ws-1", "pro")
	if err != nil {
		t.Fatalf("upgrade: %v", err)
	}
}

func TestUpgradeSubscription_ErrorOnNonExistentWorkspace(t *testing.T) {
	t.Parallel()
	cp := New(nil)

	err := cp.UpgradeSubscription("ws-nonexistent", "pro")
	if err == nil {
		t.Fatal("expected error for non-existent workspace")
	}
	if !strings.Contains(err.Error(), "no active subscription") {
		t.Errorf("expected 'no active subscription' error, got %v", err)
	}
}

func TestUpgradeSubscription_ErrorOnInvalidPlan(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	cp.CreateSubscription("ws-1", "free")

	err := cp.UpgradeSubscription("ws-1", "nonexistent-plan")
	if err == nil {
		t.Fatal("expected error for nonexistent plan")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' error, got %v", err)
	}
}

func TestUpgradeSubscription_ErrorOnCancelledSubscription(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	cp.CreateSubscription("ws-1", "free")
	cp.CancelSubscription("ws-1")

	err := cp.UpgradeSubscription("ws-1", "pro")
	if err == nil {
		t.Fatal("expected error upgrading cancelled subscription")
	}
	if !strings.Contains(err.Error(), "no active subscription") {
		t.Errorf("expected 'no active subscription' error, got %v", err)
	}
}

func TestCancelSubscription_CancelsActive(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	cp.CreateSubscription("ws-1", "pro")

	err := cp.CancelSubscription("ws-1")
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}

	// Verify it's cancelled by trying to upgrade
	err = cp.UpgradeSubscription("ws-1", "free")
	if err == nil {
		t.Fatal("expected error upgrading cancelled subscription")
	}
}

func TestCancelSubscription_ErrorOnAlreadyCancelled(t *testing.T) {
	t.Parallel()
	cp := New(nil)
	cp.CreateSubscription("ws-1", "free")
	cp.CancelSubscription("ws-1")

	err := cp.CancelSubscription("ws-1")
	if err == nil {
		t.Fatal("expected error cancelling already-cancelled subscription")
	}
}

func TestCancelSubscription_ErrorOnMissingWorkspace(t *testing.T) {
	t.Parallel()
	cp := New(nil)

	err := cp.CancelSubscription("ws-nonexistent")
	if err == nil {
		t.Fatal("expected error for missing workspace")
	}
}
