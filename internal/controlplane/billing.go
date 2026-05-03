// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package controlplane

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// StripeConfig configures Stripe billing integration.
type StripeConfig struct {
	SecretKey      string `yaml:"secret_key" json:"-"`
	WebhookSecret  string `yaml:"webhook_secret" json:"-"`
	PublishableKey string `yaml:"publishable_key" json:"publishable_key"`
	APIURL         string `yaml:"api_url" json:"api_url"`
}

// BillingManager handles subscription lifecycle with Stripe.
type BillingManager struct {
	cfg    StripeConfig
	cp     *ControlPlane
	client *http.Client
}

// NewBillingManager creates a new billing manager.
func NewBillingManager(cfg StripeConfig, cp *ControlPlane) *BillingManager {
	if cfg.APIURL == "" {
		cfg.APIURL = "https://api.stripe.com"
	}
	return &BillingManager{
		cfg:    cfg,
		cp:     cp,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// CreateCheckoutSession creates a Stripe checkout session for a workspace upgrade.
func (bm *BillingManager) CreateCheckoutSession(ctx context.Context, workspaceID, planID, successURL, cancelURL string) (string, error) {
	if bm.cfg.SecretKey == "" {
		slog.Debug("billing: stripe not configured, returning mock session")
		return fmt.Sprintf("mock_session_%s_%s_%d", workspaceID, planID, time.Now().UnixMilli()), nil
	}

	plan := bm.cp.GetPlan(planID)
	if plan == nil {
		return "", fmt.Errorf("billing: plan %q not found", planID)
	}

	payload := map[string]interface{}{
		"mode":        "subscription",
		"success_url": successURL,
		"cancel_url":  cancelURL,
		"line_items": []map[string]interface{}{
			{
				"price_data": map[string]interface{}{
					"currency":   "usd",
					"unit_amount": plan.PriceMonthly * 100,
					"recurring":  map[string]string{"interval": "month"},
					"product_data": map[string]string{
						"name":        "WorkerGraph " + plan.Name,
						"description": fmt.Sprintf("%d events/month", plan.EventsPerMonth),
					},
				},
				"quantity": 1,
			},
		},
		"metadata": map[string]string{
			"workspace_id": workspaceID,
			"plan_id":      planID,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("billing: marshal session: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bm.cfg.APIURL+"/v1/checkout/sessions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("billing: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bm.cfg.SecretKey)

	resp, err := bm.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("billing: stripe request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("billing: stripe returned %d", resp.StatusCode)
	}

	var result struct {
		ID  string `json:"id"`
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("billing: decode response: %w", err)
	}

	return result.URL, nil
}

// HandleWebhook processes Stripe webhook events for subscription lifecycle.
func (bm *BillingManager) HandleWebhook() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

		var event struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}

		switch event.Type {
		case "checkout.session.completed":
			slog.Info("billing: checkout completed")
		case "customer.subscription.updated":
			slog.Info("billing: subscription updated")
		case "customer.subscription.deleted":
			slog.Info("billing: subscription cancelled")
		case "invoice.payment_failed":
			slog.Warn("billing: payment failed")
		default:
			slog.Debug("billing: unhandled webhook event", "type", event.Type)
		}

		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"received":true}`))
	}
}

// GetPlan returns a plan by ID (helper on ControlPlane).
func (cp *ControlPlane) GetPlan(planID string) *Plan {
	cp.mu.RLock()
	defer cp.mu.RUnlock()
	p, ok := cp.plans[planID]
	if !ok {
		return nil
	}
	return &p
}

// UpgradeSubscription changes a workspace's plan.
func (cp *ControlPlane) UpgradeSubscription(workspaceID, newPlanID string) error {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	if _, ok := cp.plans[newPlanID]; !ok {
		return fmt.Errorf("plan %q not found", newPlanID)
	}
	for id, sub := range cp.subscriptions {
		if sub.WorkspaceID == workspaceID && sub.Status == "active" {
			sub.PlanID = newPlanID
			cp.subscriptions[id] = sub
			return nil
		}
	}
	return fmt.Errorf("no active subscription for workspace %q", workspaceID)
}

// CancelSubscription cancels a workspace's subscription.
func (cp *ControlPlane) CancelSubscription(workspaceID string) error {
	cp.mu.Lock()
	defer cp.mu.Unlock()
	for id, sub := range cp.subscriptions {
		if sub.WorkspaceID == workspaceID && sub.Status == "active" {
			sub.Status = "cancelled"
			cp.subscriptions[id] = sub
			return nil
		}
	}
	return fmt.Errorf("no active subscription for workspace %q", workspaceID)
}
