package rest

import (
	"io"
	"net/http"

	"github.com/workergraph/workergraph/internal/playbook"
)

// ValidatePlaybook handles POST /v1/playbooks/validate. It validates a YAML playbook.
func (h *Handler) ValidatePlaybook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	pb, err := playbook.Parse(body)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": "invalid playbook syntax"})
		return
	}
	if err := pb.Validate(); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"valid": false, "error": "playbook validation failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": true, "playbook": pb})
}

// ListPlaybookExecutions handles GET /v1/playbooks/executions.
func (h *Handler) ListPlaybookExecutions(w http.ResponseWriter, r *http.Request) {
	if h.playbookEngine == nil {
		writeJSON(w, http.StatusOK, map[string]any{"data": []interface{}{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": h.playbookEngine.ListExecutions()})
}
