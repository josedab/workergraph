// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

// SLOStore is an in-memory SLO store.
type SLOStore struct {
	parent *Store
}

func (s *Store) SLOs() storepkg.SLOStore { return &SLOStore{parent: s} }

func (ss *SLOStore) UpsertSLO(ctx context.Context, slo domain.SLO) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if slo.ID == "" {
		return storepkg.ErrEmptyID
	}

	ss.parent.muSlos.Lock()
	defer ss.parent.muSlos.Unlock()

	if ss.parent.slos == nil {
		ss.parent.slos = make(map[string]domain.SLO)
	}
	ss.parent.slos[slo.ID] = slo
	return nil
}

func (ss *SLOStore) GetSLO(ctx context.Context, id string) (domain.SLO, error) {
	if err := ctx.Err(); err != nil {
		return domain.SLO{}, err
	}

	ss.parent.muSlos.RLock()
	defer ss.parent.muSlos.RUnlock()

	slo, ok := ss.parent.slos[id]
	if !ok {
		return domain.SLO{}, storepkg.ErrNotFound
	}
	return slo, nil
}

func (ss *SLOStore) ListSLOs(ctx context.Context) ([]domain.SLO, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ss.parent.muSlos.RLock()
	defer ss.parent.muSlos.RUnlock()

	items := make([]domain.SLO, 0, len(ss.parent.slos))
	for _, slo := range ss.parent.slos {
		items = append(items, slo)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}

func (ss *SLOStore) DeleteSLO(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	ss.parent.muSlos.Lock()
	defer ss.parent.muSlos.Unlock()

	if _, ok := ss.parent.slos[id]; !ok {
		return storepkg.ErrNotFound
	}
	delete(ss.parent.slos, id)
	return nil
}
