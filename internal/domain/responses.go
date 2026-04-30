// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package domain

import "time"

// ListResponse is a generic paginated response containing data and metadata.
type ListResponse[T any] struct {
	Data []T          `json:"data"`
	Meta ResponseMeta `json:"meta"`
}

// ResponseMeta contains metadata about a list response such as count and generation time.
type ResponseMeta struct {
	Count       int       `json:"count"`
	GeneratedAt time.Time `json:"generated_at"`
}

// ListMeta is an alias for ResponseMeta used in list endpoints.
type ListMeta = ResponseMeta

// GraphResponse represents a graph of nodes and edges returned by graph queries.
type GraphResponse struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// GraphNode represents a single node in a graph response.
type GraphNode struct {
	Type       string                 `json:"type"`
	ID         string                 `json:"id"`
	Attributes map[string]interface{} `json:"attributes"`
}

// GraphEdge represents a directed edge between two nodes in a graph response.
type GraphEdge struct {
	Type string `json:"type"`
	From string `json:"from"`
	To   string `json:"to"`
}

// ErrorResponse represents a structured API error returned to clients.
type ErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}
