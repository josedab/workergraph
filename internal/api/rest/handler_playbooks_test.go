// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegisterPlaybook(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	validYAML := []byte(`name: test-playbook
description: A test playbook
trigger:
  incident_type: retry_storm
  min_severity: sev2
actions:
  - type: notify_slack
    target: "#ops"
`)

	t.Run("valid YAML returns 201", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks", bytes.NewReader(validYAML))
		req.Header.Set("Content-Type", "application/yaml")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("got %d, want 201; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid YAML returns 400", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks", bytes.NewReader([]byte("{{not yaml")))
		req.Header.Set("Content-Type", "application/yaml")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("empty body returns 400", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks", bytes.NewReader([]byte{}))
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestListPlaybooks(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("empty list", func(t *testing.T) {
		rec := performRequest(router, http.MethodGet, "/v1/playbooks")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	t.Run("after registration", func(t *testing.T) {
		yamlBody := []byte(`name: listed-playbook
description: test
trigger:
  incident_type: backlog_growth
  min_severity: sev1
actions:
  - type: notify_slack
    target: "#ops"
`)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks", bytes.NewReader(yamlBody))
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("register: got %d, want 201", rec.Code)
		}

		rec = performRequest(router, http.MethodGet, "/v1/playbooks")
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})
}

func TestApprovePlaybookExecution(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("nonexistent exec ID", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/playbooks/executions/nonexistent/approve",
			map[string]string{"approver": "admin"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("malformed JSON body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks/executions/nonexistent/approve",
			bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestRejectPlaybookExecution(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("nonexistent exec ID", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/playbooks/executions/nonexistent/reject",
			map[string]string{"rejector": "admin", "reason": "test"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("malformed JSON body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks/executions/nonexistent/reject",
			bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}

func TestRollbackPlaybookExecution(t *testing.T) {
	t.Parallel()
	router, _ := newTestRouter(t)

	t.Run("nonexistent exec ID", func(t *testing.T) {
		rec := performJSONRequest(router, http.MethodPost, "/v1/playbooks/executions/nonexistent/rollback",
			map[string]string{"actor": "admin"})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400; body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("malformed JSON body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/playbooks/executions/nonexistent/rollback",
			bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})
}
