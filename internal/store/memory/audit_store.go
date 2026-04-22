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
