// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package statuspage generates public status page data from queue and incident state.
package statuspage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// ComponentStatus represents the health of a status page component.
type ComponentStatus string

const (
	ComponentStatusOperational      ComponentStatus = "operational"
	ComponentStatusDegraded         ComponentStatus = "degraded"
	ComponentStatusPartialOutage    ComponentStatus = "partial_outage"
	ComponentStatusMajorOutage      ComponentStatus = "major_outage"
	ComponentStatusUnderMaintenance ComponentStatus = "under_maintenance"
)

// StatusComponent represents a single monitored component on the status page.
type StatusComponent struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Status      ComponentStatus `json:"status"`
	QueueIDs    []string        `json:"queue_ids"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// StatusPage holds the configuration and current state of a public status page.
type StatusPage struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	LogoURL      string            `json:"logo_url"`
	FaviconURL   string            `json:"favicon_url"`
	PrimaryColor string            `json:"primary_color"`
	Components   []StatusComponent `json:"components"`
	Incidents    []StatusIncident  `json:"incidents,omitempty"`
	OverallStatus ComponentStatus  `json:"overall_status"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// StatusIncident represents a public-facing incident on the status page.
type StatusIncident struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Impact    string    `json:"impact"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Subscriber represents a status page notification subscriber.
type Subscriber struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"` // "email" or "webhook"
	Target    string    `json:"target"`
	CreatedAt time.Time `json:"created_at"`
	Verified  bool      `json:"verified"`
}

// StatusPageConfig holds configuration for a status page instance.
type StatusPageConfig struct {
	Title        string `yaml:"title" json:"title"`
	Description  string `yaml:"description" json:"description"`
	LogoURL      string `yaml:"logo_url" json:"logo_url"`
	FaviconURL   string `yaml:"favicon_url" json:"favicon_url"`
	PrimaryColor string `yaml:"primary_color" json:"primary_color"`
}

// Generator builds status pages from live queue and incident data.
type Generator struct {
	queues         store.QueueStore
	incidents      store.IncidentStore
	mu             sync.RWMutex
	pages          map[string]*StatusPage
	subscribers    map[string][]Subscriber
	subSeq         int
	allowedOrigins map[string]struct{}
}

// NewGenerator creates a status page generator. Use SetAllowedOrigins to
// configure CORS validation for the widget endpoint.
func NewGenerator(queues store.QueueStore, incidents store.IncidentStore) *Generator {
	return &Generator{
		queues:         queues,
		incidents:      incidents,
		pages:          make(map[string]*StatusPage),
		subscribers:    make(map[string][]Subscriber),
		allowedOrigins: make(map[string]struct{}),
	}
}

// SetAllowedOrigins configures the origins permitted for widget CORS requests.
// If no origins are set, the widget endpoint rejects cross-origin requests.
func (g *Generator) SetAllowedOrigins(origins []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.allowedOrigins = make(map[string]struct{}, len(origins))
	for _, o := range origins {
		g.allowedOrigins[o] = struct{}{}
	}
}

// CreatePage creates a new status page with the given configuration.
func (g *Generator) CreatePage(id string, cfg StatusPageConfig) (*StatusPage, error) {
	if id == "" {
		return nil, fmt.Errorf("statuspage: ID is required")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	page := &StatusPage{
		ID:           id,
		Title:        cfg.Title,
		Description:  cfg.Description,
		LogoURL:      cfg.LogoURL,
		FaviconURL:   cfg.FaviconURL,
		PrimaryColor: cfg.PrimaryColor,
		Components:   make([]StatusComponent, 0),
		OverallStatus: ComponentStatusOperational,
		UpdatedAt:    time.Now().UTC(),
	}
	g.pages[id] = page
	return page, nil
}

// AddComponent adds a monitored component to a status page.
func (g *Generator) AddComponent(pageID string, comp StatusComponent) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	page, ok := g.pages[pageID]
	if !ok {
		return fmt.Errorf("statuspage: page %q not found", pageID)
	}
	if comp.UpdatedAt.IsZero() {
		comp.UpdatedAt = time.Now().UTC()
	}
	page.Components = append(page.Components, comp)
	return nil
}

// RefreshPage updates component statuses from live queue data.
func (g *Generator) RefreshPage(ctx context.Context, pageID string) (*StatusPage, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	page, ok := g.pages[pageID]
	if !ok {
		return nil, fmt.Errorf("statuspage: page %q not found", pageID)
	}

	now := time.Now().UTC()
	prevStatuses := make(map[string]ComponentStatus, len(page.Components))
	for _, c := range page.Components {
		prevStatuses[c.ID] = c.Status
	}

	for i, comp := range page.Components {
		status := ComponentStatusOperational
		for _, qid := range comp.QueueIDs {
			q, err := g.queues.GetQueue(ctx, qid)
			if err != nil {
				continue
			}
			qStatus := queueToComponentStatus(q)
			if statusSeverity(qStatus) > statusSeverity(status) {
				status = qStatus
			}
		}
		page.Components[i].Status = status
		page.Components[i].UpdatedAt = now
	}

	// Compute overall status
	page.OverallStatus = ComponentStatusOperational
	for _, comp := range page.Components {
		if statusSeverity(comp.Status) > statusSeverity(page.OverallStatus) {
			page.OverallStatus = comp.Status
		}
	}

	// Add recent incidents
	if g.incidents != nil {
		incs, err := g.incidents.ListIncidents(ctx, domain.IncidentFilters{})
		if err != nil {
			slog.Error("statuspage: failed to list incidents", "page_id", pageID, "error", err)
		}
		var recent []StatusIncident
		for _, inc := range incs {
			if now.Sub(inc.FirstSeenAt) < 24*time.Hour {
				recent = append(recent, StatusIncident{
					ID:        inc.ID,
					Title:     string(inc.IncType),
					Status:    string(inc.Status),
					Impact:    string(inc.Severity),
					CreatedAt: inc.FirstSeenAt,
					UpdatedAt: now,
				})
			}
		}
		sort.Slice(recent, func(i, j int) bool { return recent[i].CreatedAt.After(recent[j].CreatedAt) })
		page.Incidents = recent
	}

	page.UpdatedAt = now

	// Check for status changes and notify subscribers
	for _, comp := range page.Components {
		if prev, ok := prevStatuses[comp.ID]; ok && prev != comp.Status {
			g.notifySubscribers(pageID, comp)
		}
	}

	return page, nil
}

// GetPage returns the current state of a status page.
func (g *Generator) GetPage(pageID string) (*StatusPage, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	page, ok := g.pages[pageID]
	if !ok {
		return nil, fmt.Errorf("statuspage: page %q not found", pageID)
	}
	return page, nil
}

// Subscribe adds a notification subscriber to a status page.
func (g *Generator) Subscribe(pageID, subType, target string) (*Subscriber, error) {
	if target == "" {
		return nil, fmt.Errorf("statuspage: subscriber target is required")
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.pages[pageID]; !ok {
		return nil, fmt.Errorf("statuspage: page %q not found", pageID)
	}

	g.subSeq++
	sub := Subscriber{
		ID:        fmt.Sprintf("sub_%d", g.subSeq),
		Type:      subType,
		Target:    target,
		CreatedAt: time.Now().UTC(),
		Verified:  subType == "webhook", // webhooks auto-verified
	}
	g.subscribers[pageID] = append(g.subscribers[pageID], sub)
	return &sub, nil
}

// ListSubscribers returns all subscribers for a status page.
func (g *Generator) ListSubscribers(pageID string) []Subscriber {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.subscribers[pageID]
}

func (g *Generator) notifySubscribers(pageID string, comp StatusComponent) {
	slog.Debug("statuspage: component status changed", "page_id", pageID, "component_id", comp.ID, "status", comp.Status)
}

// WidgetData represents the data for an embeddable widget.
type WidgetData struct {
	Type       string          `json:"type"`
	Title      string          `json:"title"`
	Status     ComponentStatus `json:"status"`
	Components []StatusComponent `json:"components,omitempty"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// WidgetHandler serves embeddable widget data as JSON with CORS headers.
func (g *Generator) WidgetHandler(pageID string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Validate Origin against allowlist before echoing it back
		origin := r.Header.Get("Origin")
		if origin != "" {
			g.mu.RLock()
			_, allowed := g.allowedOrigins[origin]
			g.mu.RUnlock()
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		page, err := g.GetPage(pageID)
		if err != nil {
			slog.Error("statuspage: page not found", "page_id", pageID, "error", err)
			http.Error(w, `{"error":"page not found"}`, http.StatusNotFound)
			return
		}

		widgetType := r.URL.Query().Get("type")
		if widgetType == "" {
			widgetType = "health"
		}

		widget := WidgetData{
			Type:       widgetType,
			Title:      page.Title,
			Status:     page.OverallStatus,
			Components: page.Components,
			UpdatedAt:  page.UpdatedAt,
		}

		if err := json.NewEncoder(w).Encode(widget); err != nil {
			slog.Error("statuspage: failed to encode widget", "error", err)
		}
	}
}

func queueToComponentStatus(q domain.Queue) ComponentStatus {
	switch q.Status {
	case domain.QueueStatusHealthy:
		if q.RiskScore > 0.7 {
			return ComponentStatusDegraded
		}
		return ComponentStatusOperational
	case domain.QueueStatusDegraded:
		return ComponentStatusDegraded
	case domain.QueueStatusStalled:
		return ComponentStatusMajorOutage
	default:
		return ComponentStatusOperational
	}
}

func statusSeverity(s ComponentStatus) int {
	switch s {
	case ComponentStatusOperational:
		return 0
	case ComponentStatusUnderMaintenance:
		return 1
	case ComponentStatusDegraded:
		return 2
	case ComponentStatusPartialOutage:
		return 3
	case ComponentStatusMajorOutage:
		return 4
	default:
		return 0
	}
}
