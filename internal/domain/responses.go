package domain

import "time"

type ListResponse[T any] struct {
	Data []T          `json:"data"`
	Meta ResponseMeta `json:"meta"`
}

type ResponseMeta struct {
	Count       int       `json:"count"`
	GeneratedAt time.Time `json:"generated_at"`
}

type ListMeta = ResponseMeta

type GraphResponse struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

type GraphNode struct {
	Type       string                 `json:"type"`
	ID         string                 `json:"id"`
	Attributes map[string]interface{} `json:"attributes"`
}

type GraphEdge struct {
	Type string `json:"type"`
	From string `json:"from"`
	To   string `json:"to"`
}

type ErrorResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details string `json:"details"`
}
