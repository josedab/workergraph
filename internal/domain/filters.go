// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain

// QueueFilters specifies the criteria for filtering queue listings.
type QueueFilters struct {
	WorkspaceID string      `json:"workspace_id"`
	Environment string      `json:"environment"`
	RiskLevel   RiskLevel   `json:"risk_level"`
	Status      QueueStatus `json:"status"`
	OwnerID     string      `json:"owner_id"`
	Technology  Technology  `json:"technology"`
	Limit       int         `json:"limit"`
	Offset      int         `json:"offset"`
}

// JobFilters specifies the criteria for filtering job listings.
type JobFilters struct {
	WorkspaceID   string    `json:"workspace_id"`
	QueueID       string    `json:"queue_id"`
	JobID         string    `json:"job_id"`
	Status        JobStatus `json:"status"`
	JobType       string    `json:"job_type"`
	CorrelationID string    `json:"correlation_id"`
	Limit         int       `json:"limit"`
	Offset        int       `json:"offset"`
}

// WorkerFilters specifies the criteria for filtering worker listings.
type WorkerFilters struct {
	WorkspaceID string       `json:"workspace_id"`
	PoolID      string       `json:"pool_id"`
	Status      WorkerStatus `json:"status"`
	Region      string       `json:"region"`
	Technology  Technology   `json:"technology"`
	Limit       int          `json:"limit"`
	Offset      int          `json:"offset"`
}

// IncidentFilters specifies the criteria for filtering incident listings.
type IncidentFilters struct {
	WorkspaceID string           `json:"workspace_id"`
	Status      IncidentStatus   `json:"status"`
	Severity    IncidentSeverity `json:"severity"`
	QueueID     string           `json:"queue_id"`
	Limit       int              `json:"limit"`
	Offset      int              `json:"offset"`
}

// SortField defines a field name and direction used for ordering query results.
type SortField struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

// GraphQuery describes a graph traversal request with filters and sorting.
type GraphQuery struct {
	Entity  string                 `json:"entity"`
	Filters map[string]interface{} `json:"filters"`
	Include []string               `json:"include"`
	Sort    []SortField            `json:"sort"`
	Limit   int                    `json:"limit"`
}
