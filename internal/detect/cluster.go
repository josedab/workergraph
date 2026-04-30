// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package detect

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	"github.com/workergraph/workergraph/internal/store"
)

// Fingerprint generates a deduplication fingerprint for an incident based on
// detector type, affected entities, and severity.
func Fingerprint(inc domain.Incident) string {
	queueIDs := make([]string, len(inc.QueueIDs))
	copy(queueIDs, inc.QueueIDs)
	sort.Strings(queueIDs)
	raw := fmt.Sprintf("%s:%s:%s", inc.IncType, strings.Join(queueIDs, ","), inc.Severity)
	hash := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", hash[:8])
}

// ClusterEngine groups incidents by fingerprint within a sliding time window.
type ClusterEngine struct {
	mu              sync.RWMutex
	incidents       store.IncidentStore
	window          time.Duration
	clusters        map[string]*domain.IncidentCluster
	suppressions    map[string]*domain.SuppressionRule
}

// NewClusterEngine creates a clustering engine with the given window duration.
func NewClusterEngine(incidents store.IncidentStore, window time.Duration) *ClusterEngine {
	if window <= 0 {
		window = 15 * time.Minute
	}
	return &ClusterEngine{
		incidents:    incidents,
		window:       window,
		clusters:     make(map[string]*domain.IncidentCluster),
		suppressions: make(map[string]*domain.SuppressionRule),
	}
}

// AssignFingerprint computes and assigns a fingerprint to an incident.
func (ce *ClusterEngine) AssignFingerprint(inc *domain.Incident) {
	inc.Fingerprint = Fingerprint(*inc)
}

// GroupIncident adds an incident to the appropriate cluster based on fingerprint
// and time window, returning the cluster ID.
func (ce *ClusterEngine) GroupIncident(inc *domain.Incident) string {
	ce.mu.Lock()
	defer ce.mu.Unlock()

	if inc.Fingerprint == "" {
		inc.Fingerprint = Fingerprint(*inc)
	}

	for _, cluster := range ce.clusters {
		if cluster.Fingerprint == inc.Fingerprint &&
			inc.FirstSeenAt.Sub(cluster.LastSeenAt) <= ce.window {
			cluster.IncidentIDs = append(cluster.IncidentIDs, inc.ID)
			cluster.Count = len(cluster.IncidentIDs)
			if inc.FirstSeenAt.After(cluster.LastSeenAt) {
				cluster.LastSeenAt = inc.FirstSeenAt
			}
			if severityRank(inc.Severity) < severityRank(cluster.Severity) {
				cluster.Severity = inc.Severity
			}
			inc.ClusterID = cluster.ID
			return cluster.ID
		}
	}

	clusterID := fmt.Sprintf("cluster_%s_%d", inc.Fingerprint[:8], inc.FirstSeenAt.UnixNano())
	cluster := &domain.IncidentCluster{
		ID:          clusterID,
		Fingerprint: inc.Fingerprint,
		RootCause:   string(inc.IncType),
		Severity:    inc.Severity,
		Status:      domain.IncidentStatusActive,
		IncidentIDs: []string{inc.ID},
		Count:       1,
		FirstSeenAt: inc.FirstSeenAt,
		LastSeenAt:  inc.FirstSeenAt,
	}
	ce.clusters[clusterID] = cluster
	inc.ClusterID = clusterID
	return clusterID
}

// ListClusters returns all incident clusters.
func (ce *ClusterEngine) ListClusters() []domain.IncidentCluster {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	result := make([]domain.IncidentCluster, 0, len(ce.clusters))
	for _, c := range ce.clusters {
		result = append(result, *c)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].LastSeenAt.After(result[j].LastSeenAt)
	})
	return result
}

// GetCluster returns a specific cluster by ID.
func (ce *ClusterEngine) GetCluster(id string) (domain.IncidentCluster, bool) {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	c, ok := ce.clusters[id]
	if !ok {
		return domain.IncidentCluster{}, false
	}
	return *c, true
}

// AddSuppression registers a suppression rule for a fingerprint.
func (ce *ClusterEngine) AddSuppression(rule domain.SuppressionRule) {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	ce.suppressions[rule.Fingerprint] = &rule
}

// IsSuppressed checks if an incident's fingerprint is currently suppressed.
func (ce *ClusterEngine) IsSuppressed(fingerprint string) bool {
	ce.mu.RLock()
	defer ce.mu.RUnlock()

	rule, ok := ce.suppressions[fingerprint]
	if !ok {
		return false
	}
	if !rule.ExpiresAt.IsZero() && time.Now().After(rule.ExpiresAt) {
		return false
	}
	return true
}

// RebuildClusters scans all active incidents and rebuilds clusters.
func (ce *ClusterEngine) RebuildClusters(ctx context.Context) error {
	incidents, err := ce.incidents.ListIncidents(ctx, domain.IncidentFilters{})
	if err != nil {
		return fmt.Errorf("cluster: list incidents: %w", err)
	}

	ce.mu.Lock()
	ce.clusters = make(map[string]*domain.IncidentCluster)
	ce.mu.Unlock()

	for i := range incidents {
		if incidents[i].Status == domain.IncidentStatusResolved {
			continue
		}
		ce.AssignFingerprint(&incidents[i])
		ce.GroupIncident(&incidents[i])
	}
	return nil
}

func severityRank(s domain.IncidentSeverity) int {
	switch s {
	case domain.IncidentSeveritySEV1:
		return 1
	case domain.IncidentSeveritySEV2:
		return 2
	case domain.IncidentSeveritySEV3:
		return 3
	case domain.IncidentSeveritySEV4:
		return 4
	case domain.IncidentSeveritySEV5:
		return 5
	default:
		return 6
	}
}
