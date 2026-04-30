// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

func (s *Store) UpsertOwner(ctx context.Context, owner domain.Owner) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if owner.ID == "" {
		return storepkg.ErrEmptyID
	}

	s.muOwners.Lock()
	defer s.muOwners.Unlock()

	s.owners[owner.ID] = cloneOwner(owner)
	return nil
}

func (s *Store) ListOwners(ctx context.Context) ([]domain.Owner, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.muOwners.RLock()
	defer s.muOwners.RUnlock()

	items := make([]domain.Owner, 0, len(s.owners))
	for _, owner := range s.owners {
		items = append(items, cloneOwner(owner))
	}

	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func (s *Store) GetOwner(ctx context.Context, id string) (domain.Owner, error) {
	if err := ctx.Err(); err != nil {
		return domain.Owner{}, err
	}

	s.muOwners.RLock()
	defer s.muOwners.RUnlock()

	owner, ok := s.owners[id]
	if !ok {
		return domain.Owner{}, storepkg.ErrNotFound
	}
	return cloneOwner(owner), nil
}

func cloneOwner(owner domain.Owner) domain.Owner {
	return owner
}
