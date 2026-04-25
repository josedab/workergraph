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

func TestEnforcementMiddleware_SuspendedWorkspace(t *testing.T) {
	store := NewWorkspaceStore()
	store.Create(Workspace{ID: "ws-suspended", Name: "Suspended", Suspended: true})

	handler := EnforcementMiddleware(store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	ctx := WithWorkspace(req.Context(), "ws-suspended")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for suspended workspace, got %d", rec.Code)
	}
}

func TestEnforcementMiddleware_ActiveWorkspace(t *testing.T) {
	store := NewWorkspaceStore()
	store.Create(Workspace{ID: "ws-active", Name: "Active", Suspended: false})

	handler := EnforcementMiddleware(store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	ctx := WithWorkspace(req.Context(), "ws-active")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for active workspace, got %d", rec.Code)
	}
}

func TestEnforcementMiddleware_NotFoundWorkspace(t *testing.T) {
	store := NewWorkspaceStore()
	handler := EnforcementMiddleware(store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	ctx := WithWorkspace(req.Context(), "ws-nonexistent")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 for nonexistent workspace, got %d", rec.Code)
	}
}

func TestEnforcementMiddleware_DefaultWorkspacePassthrough(t *testing.T) {
	store := NewWorkspaceStore()
	handler := EnforcementMiddleware(store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/test", nil)
	ctx := WithWorkspace(req.Context(), "default")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for default workspace, got %d", rec.Code)
	}
}

func TestEnforcementMiddleware_SkipPaths(t *testing.T) {
	store := NewWorkspaceStore()
	handler := EnforcementMiddleware(store, "/health")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/health", nil)
	ctx := WithWorkspace(req.Context(), "ws-nonexistent")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 for skipped path, got %d", rec.Code)
	}
}

func TestHasPermission(t *testing.T) {
	tests := []struct {
		role   Role
		method string
		want   bool
	}{
		{RoleAdmin, "GET", true},
		{RoleAdmin, "POST", true},
		{RoleAdmin, "DELETE", true},
		{RoleOperator, "GET", true},
		{RoleOperator, "POST", true},
		{RoleOperator, "DELETE", false},
		{RoleViewer, "GET", true},
		{RoleViewer, "POST", false},
		{RoleViewer, "DELETE", false},
		{Role("unknown"), "GET", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role)+"/"+tt.method, func(t *testing.T) {
			got := HasPermission(tt.role, tt.method)
			if got != tt.want {
				t.Errorf("HasPermission(%s, %s) = %v, want %v", tt.role, tt.method, got, tt.want)
			}
		})
	}
}

func TestHasPermission_CaseInsensitive(t *testing.T) {
	if !HasPermission(RoleViewer, "get") {
		t.Error("expected case-insensitive match for GET")
	}
}

func TestRecordEvent_WithinQuota(t *testing.T) {
	meter := NewUsageMeter(nil)
	allowed, msg := meter.RecordEvent("ws-1", "free")
	if !allowed {
		t.Fatalf("expected allowed, got denied: %s", msg)
	}
}

func TestRecordEvent_ExceedsQuota(t *testing.T) {
	quotas := map[string]QuotaConfig{
		"free": {MaxEventsPerHour: 3},
	}
	meter := NewUsageMeter(quotas)

	for i := 0; i < 3; i++ {
		allowed, _ := meter.RecordEvent("ws-1", "free")
		if !allowed {
			t.Fatalf("event %d should be allowed", i+1)
		}
	}

	// 4th event should exceed quota
	allowed, msg := meter.RecordEvent("ws-1", "free")
	if allowed {
		t.Fatal("expected denied after exceeding quota")
	}
	if msg == "" {
		t.Error("expected non-empty message")
	}
}

func TestRecordEvent_UnlimitedPlan(t *testing.T) {
	meter := NewUsageMeter(nil)
	allowed, msg := meter.RecordEvent("ws-1", "enterprise")
	if !allowed {
		t.Fatalf("enterprise should be unlimited, got: %s", msg)
	}
	if msg != "unlimited" {
		t.Errorf("expected 'unlimited', got %s", msg)
	}
}

func TestRecordEvent_UnknownPlanFallsToFree(t *testing.T) {
	meter := NewUsageMeter(nil)
	allowed, _ := meter.RecordEvent("ws-1", "nonexistent")
	if !allowed {
		t.Fatal("unknown plan should fall back to free tier")
	}
}

func TestGetUsage(t *testing.T) {
	meter := NewUsageMeter(nil)

	// No usage
	count, windowEnd := meter.GetUsage("ws-1")
	if count != 0 {
		t.Errorf("expected 0, got %d", count)
	}
	if !windowEnd.IsZero() {
		t.Error("expected zero time for unknown workspace")
	}

	// Record some events
	meter.RecordEvent("ws-1", "free")
	meter.RecordEvent("ws-1", "free")

	count, windowEnd = meter.GetUsage("ws-1")
	if count != 2 {
		t.Errorf("expected 2, got %d", count)
	}
	if windowEnd.IsZero() {
		t.Error("expected non-zero window end")
	}
}

func TestQuotaEnforcementMiddleware_BlocksPostWhenExceeded(t *testing.T) {
	store := NewWorkspaceStore()
	store.Create(Workspace{ID: "ws-1", Name: "Test", Plan: "test"})
	quotas := map[string]QuotaConfig{"test": {MaxEventsPerHour: 1}}
	meter := NewUsageMeter(quotas)

	handler := QuotaEnforcementMiddleware(meter, store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First POST should succeed
	req := httptest.NewRequest("POST", "/api/data", nil)
	ctx := WithWorkspace(req.Context(), "ws-1")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("first POST should succeed, got %d", rec.Code)
	}

	// Second POST should be rate limited
	req2 := httptest.NewRequest("POST", "/api/data", nil)
	req2 = req2.WithContext(WithWorkspace(req2.Context(), "ws-1"))
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second POST should be blocked, got %d", rec2.Code)
	}
}

func TestQuotaEnforcementMiddleware_AllowsGetRegardless(t *testing.T) {
	store := NewWorkspaceStore()
	store.Create(Workspace{ID: "ws-1", Name: "Test", Plan: "test"})
	quotas := map[string]QuotaConfig{"test": {MaxEventsPerHour: 0}}
	meter := NewUsageMeter(quotas)

	handler := QuotaEnforcementMiddleware(meter, store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/api/data", nil)
	ctx := WithWorkspace(req.Context(), "ws-1")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET should always be allowed, got %d", rec.Code)
	}
}

func TestQuotaEnforcementMiddleware_DefaultWorkspacePassthrough(t *testing.T) {
	store := NewWorkspaceStore()
	meter := NewUsageMeter(nil)

	handler := QuotaEnforcementMiddleware(meter, store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("POST", "/api/data", nil)
	ctx := WithWorkspace(req.Context(), "default")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("default workspace should pass through, got %d", rec.Code)
	}
}

func TestWithRole_RoleFromContext(t *testing.T) {
	ctx := WithRole(context.Background(), RoleAdmin)
	got := RoleFromContext(ctx)
	if got != RoleAdmin {
		t.Errorf("expected admin, got %s", got)
	}
}

func TestRoleFromContext_DefaultsToViewer(t *testing.T) {
	got := RoleFromContext(context.Background())
	if got != RoleViewer {
		t.Errorf("expected viewer default, got %s", got)
	}
}

func TestMiddleware_QueryParam(t *testing.T) {
	var captured string
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test?workspace_id=ws-query", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if captured != "ws-query" {
		t.Errorf("expected ws-query, got %s", captured)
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
