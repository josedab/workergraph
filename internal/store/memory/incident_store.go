// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertIncident(ctx context.Context, incident domain.Incident) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if incident.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muIncidents.Lock()
	defer s.muIncidents.Unlock()

	s.incidents[incident.ID] = cloneIncident(incident)
	return nil
}

func (s *Store) ListIncidents(ctx context.Context, filters domain.IncidentFilters) ([]domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muIncidents.RLock()
	defer s.muIncidents.RUnlock()

	items := make([]domain.Incident, 0, len(s.incidents))
	for _, incident := range s.incidents {
		if filters.WorkspaceID != "" && incident.WorkspaceID != filters.WorkspaceID {
			continue
		}
		if filters.Status != "" && incident.Status != filters.Status {
			continue
		}
		if filters.Severity != "" && incident.Severity != filters.Severity {
			continue
		}
		if filters.QueueID != "" && !contains(incident.QueueIDs, filters.QueueID) {
			continue
		}
		items = append(items, cloneIncident(incident))
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].FirstSeenAt.Equal(items[j].FirstSeenAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].FirstSeenAt.After(items[j].FirstSeenAt)
	})
	return applyLimitOffset(items, filters.Offset, filters.Limit), nil
}

func (s *Store) GetIncident(ctx context.Context, id string) (domain.Incident, error) {
	if err := ctx.Err(); err != nil {
		return domain.Incident{}, err
	}

	s.muIncidents.RLock()
	defer s.muIncidents.RUnlock()

	incident, ok := s.incidents[id]
	if !ok {
		return domain.Incident{}, storepkg.ErrNotFound
	}
	return cloneIncident(incident), nil
}

func cloneIncident(incident domain.Incident) domain.Incident {
	incident.QueueIDs = append([]string(nil), incident.QueueIDs...)
	if incident.Findings != nil {
		findings := make([]domain.Finding, len(incident.Findings))
		for i, f := range incident.Findings {
			f.EvidenceRefs = append([]string(nil), f.EvidenceRefs...)
			findings[i] = f
		}
		incident.Findings = findings
	}
	return incident
}
