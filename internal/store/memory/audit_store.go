// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

const maxAuditEntries = 10000

func (s *Store) AppendAuditEntry(ctx context.Context, entry domain.AuditEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if entry.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muAudit.Lock()
	defer s.muAudit.Unlock()

	s.audit = append(s.audit, cloneAuditEntry(entry))
	if len(s.audit) > maxAuditEntries {
		s.audit = s.audit[len(s.audit)-maxAuditEntries:]
	}
	return nil
}

func (s *Store) ListAuditEntries(ctx context.Context) ([]domain.AuditEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muAudit.RLock()
	defer s.muAudit.RUnlock()

	entries := make([]domain.AuditEntry, len(s.audit))
	for i, e := range s.audit {
		entries[i] = cloneAuditEntry(e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].CreatedAt.Equal(entries[j].CreatedAt) {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	return entries, nil
}

func (s *Store) ListAuditEntriesFiltered(ctx context.Context, targetType, targetID string, limit int) ([]domain.AuditEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muAudit.RLock()
	defer s.muAudit.RUnlock()

	items := make([]domain.AuditEntry, 0)
	for _, e := range s.audit {
		if targetType != "" && e.TargetType != targetType {
			continue
		}
		if targetID != "" && e.TargetID != targetID {
			continue
		}
		items = append(items, cloneAuditEntry(e))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func cloneAuditEntry(entry domain.AuditEntry) domain.AuditEntry {
	if entry.Detail != nil {
		detail := make(map[string]interface{}, len(entry.Detail))
		for k, v := range entry.Detail {
			detail[k] = v
		}
		entry.Detail = detail
	}
	return entry
}
