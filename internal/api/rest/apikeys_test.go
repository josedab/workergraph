// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/auth"
	rest "github.com/workergraph/workergraph/internal/api/rest"
)

func setupAPIKeyRouter() (*chi.Mux, *auth.KeyStore) {
	ks := auth.NewKeyStore()
	handler := rest.NewAPIKeyHandler(ks)

	r := chi.NewRouter()
	r.Post("/v1/api-keys", handler.CreateKey)
	r.Get("/v1/api-keys", handler.ListKeys)
	r.Delete("/v1/api-keys/{key_id}", handler.RevokeKey)
	return r, ks
}

func TestCreateKeyValid(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	body, _ := json.Marshal(map[string]string{"name": "test-key", "role": "viewer"})
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["key"] == nil || resp["key"] == "" {
		t.Fatal("expected 'key' in response")
	}
	if resp["key_info"] == nil {
		t.Fatal("expected 'key_info' in response")
	}
}

func TestCreateKeyMissingName(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	body, _ := json.Marshal(map[string]string{"role": "viewer"})
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestCreateKeyInvalidDuration(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	body, _ := json.Marshal(map[string]string{"name": "test", "role": "admin", "expires_in": "not-a-duration"})
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestListKeys(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	// Create a key via handler
	body, _ := json.Marshal(map[string]string{"name": "test-key", "role": "viewer"})
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// Now list
	req = httptest.NewRequest(http.MethodGet, "/v1/api-keys", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, ok := resp["data"].([]interface{})
	if !ok {
		t.Fatalf("expected 'data' array in response, got %T", resp["data"])
	}
	if len(data) < 1 {
		t.Fatal("expected at least 1 key in list")
	}
}

func TestRevokeKey(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	// Create a key
	body, _ := json.Marshal(map[string]string{"name": "to-revoke", "role": "admin"})
	req := httptest.NewRequest(http.MethodPost, "/v1/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var createResp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &createResp)
	keyInfo := createResp["key_info"].(map[string]interface{})
	keyID := keyInfo["id"].(string)

	// Revoke it
	req = httptest.NewRequest(http.MethodDelete, "/v1/api-keys/"+keyID, nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestRevokeUnknownKey(t *testing.T) {
	router, _ := setupAPIKeyRouter()

	req := httptest.NewRequest(http.MethodDelete, "/v1/api-keys/nonexistent-key", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rr.Code, rr.Body.String())
	}
}
