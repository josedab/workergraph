package rest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/workergraph/workergraph/internal/adapter"
	"github.com/workergraph/workergraph/internal/domain"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
	"github.com/workergraph/workergraph/internal/store"
)

// callerWorkspaceID returns the WorkspaceID from the authenticated API key
// context. Returns empty string when RBAC is not active.
func callerWorkspaceID(ctx context.Context) string {
	if key := apimiddleware.GetAPIKey(ctx); key != nil {
		return key.WorkspaceID
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	buf, err := json.Marshal(data)
	if err != nil {
		slog.Error("failed to encode response", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	if _, err := w.Write(buf); err != nil {
		slog.Error("failed to write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, domain.ErrorResponse{Code: status, Message: message, Details: http.StatusText(status)})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	limitedBody := io.LimitReader(r.Body, 1<<20)
	decoder := json.NewDecoder(limitedBody)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func (h *Handler) writeStoreError(w http.ResponseWriter, err error, fallback string) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, fallback)
		return
	}
	if err == nil {
		writeError(w, http.StatusNotFound, fallback)
		return
	}
	slog.Error("internal store error", "error", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func (h *Handler) adapterHealth(r *http.Request) map[string]adapter.HealthStatus {
	if h.adapters == nil {
		return map[string]adapter.HealthStatus{}
	}
	return h.adapters.HealthAll(r.Context())
}

func (h *Handler) droppedEvents() int64 {
	if h.bus == nil {
		return 0
	}
	return h.bus.Dropped()
}

func parsePagination(r *http.Request) (int, int, error) {
	limit, err := parseOptionalInt(r.URL.Query().Get("limit"))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid limit: %w", err)
	}
	offset, err := parseOptionalInt(r.URL.Query().Get("offset"))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid offset: %w", err)
	}
	return limit, offset, nil
}

func parseOptionalInt(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	if parsed < 0 {
		return 0, fmt.Errorf("must be >= 0")
	}
	const maxLimit = 1000
	if parsed > maxLimit {
		return maxLimit, nil
	}
	return parsed, nil
}

func (h *Handler) findAttemptsByJob(ctx context.Context, jobID string) ([]domain.Attempt, error) {
	return h.attempts.ListAttempts(ctx, domain.JobFilters{JobID: jobID})
}

func (h *Handler) findOwner(ctx context.Context, ownerID string) (domain.Owner, bool, error) {
	owner, err := h.owners.GetOwner(ctx, ownerID)
	if err != nil {
		return domain.Owner{}, false, nil
	}
	return owner, true, nil
}

func (h *Handler) findRemediationPlan(ctx context.Context, planID string) (domain.RemediationPlan, bool, error) {
	plans, err := h.remediations.ListRemediationPlans(ctx)
	if err != nil {
		return domain.RemediationPlan{}, false, err
	}
	for _, plan := range plans {
		if plan.ID == planID {
			return plan, true, nil
		}
	}
	return domain.RemediationPlan{}, false, nil
}

func (h *Handler) findRemediationPlans(ctx context.Context, incidentID string) ([]domain.RemediationPlan, error) {
	plans, err := h.remediations.ListRemediationPlans(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]domain.RemediationPlan, 0)
	for _, plan := range plans {
		if plan.IncidentID == incidentID {
			items = append(items, plan)
		}
	}
	return items, nil
}

func (h *Handler) findAuditEntries(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error) {
	entries, err := h.audit.ListAuditEntries(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]domain.AuditEntry, 0)
	for _, entry := range entries {
		if targetType != "" && entry.TargetType != targetType {
			continue
		}
		if targetID != "" && entry.TargetID != targetID {
			continue
		}
		items = append(items, entry)
	}
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func newID(prefix string) string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(buffer))
}

const storeTimeout = 15 * time.Second

// storeCtx returns a context with a 15-second timeout for store operations.
func storeCtx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), storeTimeout)
}
