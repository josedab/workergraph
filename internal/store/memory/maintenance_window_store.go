// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package memory

import (
	"context"
	"sort"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

// MaintenanceWindowStore is an in-memory maintenance window store.
type MaintenanceWindowStore struct {
	parent *Store
}

func (s *Store) MaintenanceWindows() storepkg.MaintenanceWindowStore {
	return &MaintenanceWindowStore{parent: s}
}

func (ms *MaintenanceWindowStore) UpsertMaintenanceWindow(ctx context.Context, mw domain.MaintenanceWindow) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if mw.ID == "" {
		return storepkg.ErrEmptyID
	}

	ms.parent.muMaintenanceWindows.Lock()
	defer ms.parent.muMaintenanceWindows.Unlock()

	if ms.parent.maintenanceWindows == nil {
		ms.parent.maintenanceWindows = make(map[string]domain.MaintenanceWindow)
	}
	ms.parent.maintenanceWindows[mw.ID] = mw
	return nil
}

func (ms *MaintenanceWindowStore) GetMaintenanceWindow(ctx context.Context, id string) (domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return domain.MaintenanceWindow{}, err
	}

	ms.parent.muMaintenanceWindows.RLock()
	defer ms.parent.muMaintenanceWindows.RUnlock()

	mw, ok := ms.parent.maintenanceWindows[id]
	if !ok {
		return domain.MaintenanceWindow{}, storepkg.ErrNotFound
	}
	return mw, nil
}

func (ms *MaintenanceWindowStore) ListMaintenanceWindows(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ms.parent.muMaintenanceWindows.RLock()
	defer ms.parent.muMaintenanceWindows.RUnlock()

	items := make([]domain.MaintenanceWindow, 0, len(ms.parent.maintenanceWindows))
	for _, mw := range ms.parent.maintenanceWindows {
		items = append(items, mw)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].StartTime.Before(items[j].StartTime) })
	return items, nil
}

func (ms *MaintenanceWindowStore) DeleteMaintenanceWindow(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	ms.parent.muMaintenanceWindows.Lock()
	defer ms.parent.muMaintenanceWindows.Unlock()

	if _, ok := ms.parent.maintenanceWindows[id]; !ok {
		return storepkg.ErrNotFound
	}
	delete(ms.parent.maintenanceWindows, id)
	return nil
}

func (ms *MaintenanceWindowStore) ListActiveWindows(ctx context.Context, now time.Time) ([]domain.MaintenanceWindow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ms.parent.muMaintenanceWindows.RLock()
	defer ms.parent.muMaintenanceWindows.RUnlock()

	var active []domain.MaintenanceWindow
	for _, mw := range ms.parent.maintenanceWindows {
		if mw.IsActive(now) {
			active = append(active, mw)
		}
	}
	return active, nil
}
