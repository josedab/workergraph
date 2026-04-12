package rest

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
)

func NewRouter(h *Handler, corsOrigins []string) http.Handler {
	r := chi.NewRouter()
	r.Use(apimiddleware.Logger)
	r.Use(apimiddleware.Recovery)
	r.Use(apimiddleware.CORS(corsOrigins))
	r.Use(apimiddleware.RequestID)

	r.Get("/v1/queues", h.ListQueues)
	r.Get("/v1/queues/{queue_id}", h.GetQueue)
	r.Get("/v1/jobs/{job_id}", h.GetJob)
	r.Get("/v1/workers", h.ListWorkers)
	r.Get("/v1/incidents", h.ListIncidents)
	r.Get("/v1/incidents/{incident_id}", h.GetIncident)
	r.Post("/v1/graph/query", h.GraphQuery)
	r.Post("/v1/remediations/plan", h.PlanRemediation)
	r.Post("/v1/remediations/{id}/approve", h.ApproveRemediation)
	r.Post("/v1/adapters/register", h.RegisterAdapter)
	r.Get("/v1/policies", h.ListPolicies)
	r.Get("/health", h.HealthCheck)
	r.Get("/v1/adapters/health", h.GetAdaptersHealth)

	return r
}
