// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemediationStatusCommand_SendsCorrectRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/remediations/loop/status" {
			t.Errorf("expected path /v1/remediations/loop/status, got %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"enabled": false})
	}))
	defer srv.Close()

	cmd := newRemediationCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"status", "--server", srv.URL})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(buf.String(), `"enabled": false`) {
		t.Errorf("expected output to contain enabled=false, got %s", buf.String())
	}
}

func TestRemediationApprovalsListCommand_SendsCorrectRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/remediations/loop/approvals" {
			t.Errorf("expected path /v1/remediations/loop/approvals, got %s", r.URL.Path)
		}
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"data": []interface{}{}})
	}))
	defer srv.Close()

	cmd := newRemediationCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"approvals", "list", "--server", srv.URL})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemediationApprovalsApproveCommand_SendsCorrectRequest(t *testing.T) {
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/remediations/loop/approvals/plan-123/approve" {
			t.Errorf("expected path /v1/remediations/loop/approvals/plan-123/approve, got %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"status": "approved", "plan_id": "plan-123"})
	}))
	defer srv.Close()

	cmd := newRemediationCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"approvals", "approve", "plan-123", "--server", srv.URL, "--approver", "ops@example.com"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotBody["approver"] != "ops@example.com" {
		t.Errorf("expected approver=ops@example.com, got %q", gotBody["approver"])
	}
}

func TestRemediationApprovalsApproveCommand_RequiresPlanID(t *testing.T) {
	cmd := newRemediationCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"approvals", "approve"})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when plan-id argument is missing")
	}
}

func TestRemediationApprovalsApproveCommand_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"no pending approval for that plan"}`))
	}))
	defer srv.Close()

	cmd := newRemediationCommand()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"approvals", "approve", "does-not-exist", "--server", srv.URL})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for 404 response")
	}
}
