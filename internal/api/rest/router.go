// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package rest

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/workergraph/workergraph/internal/auth"
	apimiddleware "github.com/workergraph/workergraph/internal/middleware"
	"github.com/workergraph/workergraph/internal/tenant"
)

// RouterConfig holds configuration for the REST router.
type RouterConfig struct {
	CORSOrigins []string
	APIKey      string
	RateLimit   int
	KeyStore    *auth.KeyStore
	AuthEnabled bool
}

// NewRouter constructs a chi router with the standard middleware stack
// (logging, recovery, security headers, CORS, request IDs) and optional
// API key authentication and rate limiting based on RouterConfig.
func NewRouter(h *Handler, cfg RouterConfig) http.Handler {
	r := chi.NewRouter()
	r.Use(apimiddleware.Logger)
	r.Use(apimiddleware.Recovery)
	r.Use(apimiddleware.SecurityHeaders)
	r.Use(apimiddleware.CORS(cfg.CORSOrigins))
	r.Use(apimiddleware.RequestID)

	if cfg.APIKey != "" {
		r.Use(apimiddleware.APIKeyAuth(cfg.APIKey, "/health"))
	}
	if cfg.RateLimit > 0 {
		r.Use(apimiddleware.RateLimiter(cfg.RateLimit))
	}
	if cfg.AuthEnabled && cfg.KeyStore != nil {
		r.Use(apimiddleware.RBACAuth(cfg.KeyStore, "/health", "/metrics"))
	}

	// Workspace context extraction for multi-tenant isolation
	r.Use(tenant.Middleware)

	r.Get("/v1/queues", h.ListQueues)
	r.Get("/v1/queues/{queue_id}", h.GetQueue)
	r.Get("/v1/queues/{queue_id}/metrics", h.QueueMetrics)
	r.Get("/v1/queues/{queue_id}/forecast", h.QueueForecast)
	r.Get("/v1/queues/{queue_id}/capacity-plan", h.QueueCapacityPlan)
	r.Get("/v1/jobs/{job_id}", h.GetJob)
	r.Get("/v1/workers", h.ListWorkers)
	r.Get("/v1/incidents", h.ListIncidents)
	r.Get("/v1/incidents/{incident_id}", h.GetIncident)
	r.Get("/v1/incidents/{incident_id}/root-cause", h.GetIncidentRootCause)
	r.Post("/v1/incidents/{incident_id}/root-cause/feedback", h.SubmitRCAFeedback)
	r.Get("/v1/incidents/{incident_id}/root-cause/feedback", h.GetRCAFeedback)
	r.Get("/v1/rca/feedback/stats", h.GetRCAFeedbackStats)
	r.Get("/v1/incidents/clusters", h.ListIncidentClusters)
	r.Post("/v1/incidents/{incident_id}/action", h.IncidentAction)
	r.Get("/v1/incidents/{incident_id}/correlations", h.GetIncidentCorrelations)
	r.Get("/v1/incidents/{incident_id}/cascade", h.GetCascadeAnalysis)
	r.Get("/v1/correlations/cascades", h.ListCascadeCorrelations)
	r.Post("/v1/deployments", h.CreateDeployment)
	r.Get("/v1/deployments", h.ListDeployments)

	// SLO management routes
	r.Get("/v1/slos", h.ListSLOs)
	r.Post("/v1/slos", h.CreateSLO)
	r.Get("/v1/slos/{slo_id}", h.GetSLO)
	r.Delete("/v1/slos/{slo_id}", h.DeleteSLO)

	// Event replay routes
	r.Get("/v1/snapshot", h.GetSnapshot)
	r.Get("/v1/snapshot/diff", h.GetSnapshotDiff)

	// Transaction trace routes
	r.Get("/v1/traces", h.ListTraces)
	r.Get("/v1/traces/slos", h.ListTransactionSLOs)
	r.Post("/v1/traces/slos", h.CreateTransactionSLO)
	r.Get("/v1/traces/{correlation_id}", h.GetTrace)
	r.Get("/v1/traces/{correlation_id}/flow", h.GetTransactionFlow)

	// Time-travel replay routes
	r.Post("/v1/replay/sessions", h.CreateReplaySession)
	r.Get("/v1/replay/sessions/{session_id}", h.GetReplaySession)
	r.Post("/v1/replay/sessions/{session_id}/forward", h.StepReplayForward)
	r.Post("/v1/replay/sessions/{session_id}/backward", h.StepReplayBackward)
	r.Post("/v1/replay/sessions/{session_id}/jump", h.JumpReplayToStep)

	// FinOps cost routes
	r.Get("/v1/cost/queues", h.GetCostQueues)
	r.Get("/v1/cost/owners", h.GetCostOwners)
	r.Get("/v1/cost/anomalies", h.GetCostAnomalies)

	// Federation routes
	r.Get("/v1/federation/clusters", h.ListFederationClusters)
	r.Post("/v1/federation/clusters", h.RegisterFederationCluster)
	r.Post("/v1/federation/snapshots", h.PushFederationSnapshot)
	r.Post("/v1/federation/heartbeat", h.FederationHeartbeat)
	r.Get("/v1/federation/health", h.GetFederationGlobalHealth)
	r.Get("/v1/federation/incidents", h.GetFederationIncidents)

	// ChatOps / NLQ routes
	r.Post("/v1/query", h.QueryNLQ)

	// Compliance reporting routes
	r.Get("/v1/compliance/frameworks", h.ListComplianceFrameworks)
	r.Post("/v1/compliance/reports", h.GenerateComplianceReport)
	r.Get("/v1/query/suggestions", h.QuerySuggestions)
	r.Post("/v1/graph/query", h.GraphQuery)
	r.Post("/v1/remediations/plan", h.PlanRemediation)
	r.Post("/v1/remediations/{id}/approve", h.ApproveRemediation)
	r.Get("/v1/remediations/loop/status", h.GetResolutionLoopStatus)
	r.Get("/v1/remediations/loop/approvals", h.ListPendingRemediationApprovals)
	r.Post("/v1/remediations/loop/approvals/{plan_id}/approve", h.ApproveRemediationPlan)
	r.Post("/v1/adapters/register", h.RegisterAdapter)
	r.Get("/v1/policies", h.ListPolicies)
	r.Get("/health", h.HealthCheck)
	r.Get("/metrics", h.Metrics)
	r.Get("/v1/adapters/health", h.GetAdaptersHealth)

	// Workspace management routes
	r.Post("/v1/workspaces", h.CreateWorkspace)
	r.Get("/v1/workspaces", h.ListWorkspaces)
	r.Post("/v1/workspaces/{workspace_id}/invitations", h.InviteToWorkspace)

	// Playbook routes
	r.Post("/v1/playbooks", h.RegisterPlaybook)
	r.Get("/v1/playbooks", h.ListPlaybooks)
	r.Post("/v1/playbooks/validate", h.ValidatePlaybook)
	r.Get("/v1/playbooks/executions", h.ListPlaybookExecutions)
	r.Get("/v1/playbooks/executions/{exec_id}", h.GetPlaybookExecution)
	r.Post("/v1/playbooks/executions/{exec_id}/approve", h.ApprovePlaybookExecution)
	r.Post("/v1/playbooks/executions/{exec_id}/reject", h.RejectPlaybookExecution)
	r.Post("/v1/playbooks/executions/{exec_id}/rollback", h.RollbackPlaybookExecution)

	// API key management routes
	if cfg.KeyStore != nil {
		keyHandler := NewAPIKeyHandler(cfg.KeyStore)
		r.Post("/v1/api-keys", keyHandler.CreateKey)
		r.Get("/v1/api-keys", keyHandler.ListKeys)
		r.Delete("/v1/api-keys/{key_id}", keyHandler.RevokeKey)
	}

	// Alert routing and fatigue endpoints
	r.Get("/v1/alerts/states", h.ListAlertStates)
	r.Post("/v1/alerts/{incident_id}/acknowledge", h.AcknowledgeAlert)
	r.Post("/v1/alerts/{fingerprint}/snooze", h.SnoozeAlert)
	r.Get("/v1/alerts/fatigue/{fingerprint}", h.GetAlertFatigue)
	r.Get("/v1/alerts/fatigue/report", h.GetAlertFatigueReport)

	// Anomaly fingerprinting endpoints
	r.Get("/v1/fingerprints", h.ListFingerprints)
	r.Get("/v1/fingerprints/{id}", h.GetFingerprint)
	r.Post("/v1/fingerprints/match", h.GetPlaybookSuggestions)

	// Federation mesh endpoints
	r.Get("/v1/federation/mesh/peers", h.ListMeshPeers)
	r.Post("/v1/federation/mesh/peers", h.AddMeshPeer)
	r.Delete("/v1/federation/mesh/peers/{node_id}", h.RemoveMeshPeer)
	r.Get("/v1/federation/mesh/leader", h.GetMeshLeader)
	r.Get("/v1/federation/mesh/incidents", h.GetCrossRegionIncidents)
	r.Post("/v1/federation/mesh/gossip", h.ReceiveGossip)

	// War room endpoints
	r.Get("/v1/rooms", h.ListWarRooms)
	r.Post("/v1/rooms", h.CreateWarRoom)
	r.Get("/v1/rooms/{room_id}", h.GetWarRoom)
	r.Post("/v1/rooms/{room_id}/annotations", h.AddWarRoomAnnotation)
	r.Post("/v1/rooms/{room_id}/resolve", h.ResolveWarRoom)
	r.Get("/v1/rooms/{room_id}/report", h.GetWarRoomReport)

	// SSE streaming endpoint
	sseHandler := NewSSEHandler(h.bus, cfg.AuthEnabled)
	r.Get("/v1/stream", sseHandler.ServeHTTP)

	// Correlation graph endpoints
	r.Get("/v1/incidents/{incident_id}/correlation-graph", h.GetIncidentCorrelationGraph)
	r.Get("/v1/correlations/query", h.QueryCorrelations)

	// WebSocket streaming endpoint
	wsHandler := NewWebSocketHandler(h.bus, cfg.AuthEnabled, cfg.CORSOrigins)
	r.Get("/v1/ws", wsHandler.ServeHTTP)

	// Plugin management routes
	r.Get("/v1/plugins", h.ListPlugins)
	r.Post("/v1/plugins", h.InstallPlugin)
	r.Get("/v1/plugins/sdk-info", h.PluginSDKInfo)
	r.Get("/v1/plugins/{name}/{version}", h.GetPlugin)
	r.Delete("/v1/plugins/{name}/{version}", h.RemovePlugin)
	r.Get("/v1/marketplace/plugins", h.SearchMarketplace)

	// Chaos engineering and GameDay routes
	chaosH := NewChaosHandler()
	r.Post("/v1/chaos/faults", chaosH.InjectFault)
	r.Get("/v1/chaos/faults", chaosH.ListFaults)
	r.Delete("/v1/chaos/faults/{id}", chaosH.AbortFault)
	r.Post("/v1/gameday", chaosH.CreateGameDay)
	r.Get("/v1/gameday", chaosH.ListGameDays)
	r.Get("/v1/gameday/{id}", chaosH.GetGameDay)
	r.Post("/v1/gameday/{id}/start", chaosH.StartGameDay)
	r.Post("/v1/gameday/{id}/abort", chaosH.AbortGameDay)

	return r
}
