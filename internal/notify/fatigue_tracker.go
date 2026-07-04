// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package notify

import (
	"sync"
	"time"
)

// fatigueTracker tracks alert frequency per fingerprint to detect flapping
// and manage snooze windows. It is a standalone collaborator of AlertRouter
// so that fatigue/snooze bookkeeping can change independently of rule
// matching, escalation tracking, and channel dispatch.
type fatigueTracker struct {
	mu                 sync.RWMutex
	metrics            map[string]*FatigueMetrics
	fatigueWindow      time.Duration
	flappingThreshold  int
	autoSnoozeDuration time.Duration
}

func newFatigueTracker(fatigueWindow time.Duration, flappingThreshold int, autoSnoozeDuration time.Duration) *fatigueTracker {
	return &fatigueTracker{
		metrics:            make(map[string]*FatigueMetrics),
		fatigueWindow:      fatigueWindow,
		flappingThreshold:  flappingThreshold,
		autoSnoozeDuration: autoSnoozeDuration,
	}
}

// track records an alert occurrence for fingerprint, resetting the window
// if the previous one has expired. severity is accepted for parity with the
// call site but is not otherwise used, matching prior behavior.
func (ft *fatigueTracker) track(fingerprint, severity string) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	now := time.Now()
	m, ok := ft.metrics[fingerprint]
	if !ok {
		ft.metrics[fingerprint] = &FatigueMetrics{
			Fingerprint:  fingerprint,
			AlertCount:   1,
			WindowStart:  now,
			TriggerCount: 1,
		}
		return
	}

	if now.Sub(m.WindowStart) > ft.fatigueWindow {
		m.AlertCount = 1
		m.WindowStart = now
		m.TriggerCount = 1
		m.ResolveCount = 0
		m.IsFlapping = false
	} else {
		m.AlertCount++
		m.TriggerCount++
	}
}

func (ft *fatigueTracker) isFlapping(fingerprint string) bool {
	ft.mu.RLock()
	defer ft.mu.RUnlock()
	m, ok := ft.metrics[fingerprint]
	if !ok {
		return false
	}
	return m.AlertCount >= ft.flappingThreshold
}

func (ft *fatigueTracker) isSnoozed(fingerprint string) bool {
	ft.mu.RLock()
	defer ft.mu.RUnlock()
	m, ok := ft.metrics[fingerprint]
	if !ok {
		return false
	}
	if m.SnoozeUntil.IsZero() {
		return false
	}
	return time.Now().Before(m.SnoozeUntil)
}

func (ft *fatigueTracker) autoSnooze(fingerprint string) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	m, ok := ft.metrics[fingerprint]
	if !ok {
		return
	}
	m.IsFlapping = true
	m.SnoozeUntil = time.Now().Add(ft.autoSnoozeDuration)
}

// snooze manually snoozes fingerprint for the given duration, replacing any
// existing fatigue metrics for it (matching prior AlertRouter.SnoozeAlert
// behavior).
func (ft *fatigueTracker) snooze(fingerprint string, duration time.Duration) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.metrics[fingerprint] = &FatigueMetrics{
		Fingerprint: fingerprint,
		SnoozeUntil: time.Now().Add(duration),
		IsFlapping:  false,
	}
}

// get returns a copy of the fatigue metrics for fingerprint, if any.
func (ft *fatigueTracker) get(fingerprint string) (*FatigueMetrics, bool) {
	ft.mu.RLock()
	defer ft.mu.RUnlock()
	m, ok := ft.metrics[fingerprint]
	if !ok {
		return nil, false
	}
	cp := *m
	return &cp, true
}
