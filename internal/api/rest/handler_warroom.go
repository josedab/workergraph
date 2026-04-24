package rest

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/workergraph/workergraph/internal/warroom"
)

// ListWarRooms handles GET /v1/rooms.
func (h *Handler) ListWarRooms(w http.ResponseWriter, r *http.Request) {
	status := warroom.RoomStatus(r.URL.Query().Get("status"))
	rooms := h.warRoomStore.ListRooms(status)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": rooms,
		"meta": map[string]any{"count": len(rooms), "generated_at": time.Now().UTC()},
	})
}

// CreateWarRoom handles POST /v1/rooms.
func (h *Handler) CreateWarRoom(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IncidentID string `json:"incident_id"`
		Title      string `json:"title"`
		CreatedBy  string `json:"created_by"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.IncidentID == "" {
		writeError(w, http.StatusBadRequest, "incident_id is required")
		return
	}
	room, err := h.warRoomStore.CreateRoom(body.IncidentID, body.Title, body.CreatedBy)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": room})
}

// GetWarRoom handles GET /v1/rooms/{room_id}.
func (h *Handler) GetWarRoom(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room_id")
	room, err := h.warRoomStore.GetRoom(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": room})
}

// AddWarRoomAnnotation handles POST /v1/rooms/{room_id}/annotations.
func (h *Handler) AddWarRoomAnnotation(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room_id")
	var body struct {
		UserID   string `json:"user_id"`
		Text     string `json:"text"`
		Category string `json:"category"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ann, err := h.warRoomStore.AddAnnotation(roomID, body.UserID, body.Text, body.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": ann})
}

// ResolveWarRoom handles POST /v1/rooms/{room_id}/resolve.
func (h *Handler) ResolveWarRoom(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room_id")
	if err := h.warRoomStore.ResolveRoom(roomID); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "resolved"})
}

// GetWarRoomReport handles GET /v1/rooms/{room_id}/report.
func (h *Handler) GetWarRoomReport(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "room_id")
	report, err := h.warRoomSync.GenerateEnhancedReport(roomID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": report})
}
