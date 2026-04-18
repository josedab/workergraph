package tenant

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithWorkspace_FromContext(t *testing.T) {
	ctx := WithWorkspace(context.Background(), "ws-123")
	got, err := FromContext(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "ws-123" {
		t.Errorf("expected ws-123, got %s", got)
	}
}

func TestFromContext_Empty(t *testing.T) {
	_, err := FromContext(context.Background())
	if err != ErrNoWorkspace {
		t.Errorf("expected ErrNoWorkspace, got %v", err)
	}
}

func TestMiddleware_Header(t *testing.T) {
	var captured string
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("X-Workspace-ID", "ws-test")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if captured != "ws-test" {
		t.Errorf("expected ws-test, got %s", captured)
	}
}

func TestMiddleware_Default(t *testing.T) {
	var captured string
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if captured != "default" {
		t.Errorf("expected default, got %s", captured)
	}
}

func TestWorkspaceStore_CRUD(t *testing.T) {
	s := NewWorkspaceStore()

	err := s.Create(Workspace{ID: "ws-1", Name: "Test Corp", OwnerEmail: "test@example.com", Plan: "pro"})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	ws, err := s.Get("ws-1")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}
	if ws.Name != "Test Corp" {
		t.Errorf("expected Test Corp, got %s", ws.Name)
	}

	list := s.List()
	if len(list) != 1 {
		t.Errorf("expected 1 workspace, got %d", len(list))
	}

	// Duplicate creation
	err = s.Create(Workspace{ID: "ws-1"})
	if err == nil {
		t.Error("expected error for duplicate workspace")
	}
}

func TestWorkspaceStore_Invitations(t *testing.T) {
	s := NewWorkspaceStore()
	s.Create(Workspace{ID: "ws-1", Name: "Test"})

	err := s.CreateInvitation(Invitation{WorkspaceID: "ws-1", Email: "user@test.com", Role: "viewer"})
	if err != nil {
		t.Fatalf("create invitation failed: %v", err)
	}

	invs := s.ListInvitations("ws-1")
	if len(invs) != 1 {
		t.Errorf("expected 1 invitation, got %d", len(invs))
	}
	if invs[0].Status != "pending" {
		t.Errorf("expected pending status, got %s", invs[0].Status)
	}
}
