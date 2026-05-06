// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package remediation

import "context"

// CaptureBaseline records the current backlog depth for each queue involved
// in an incident, so later verification steps can detect whether a
// remediation actually improved conditions rather than relying solely on
// queue status.
func (rl *ResolutionLoop) CaptureBaseline(ctx context.Context, state *IncidentState, queueIDs []string) {
	baseline := make(map[string]float64, len(queueIDs))
	for _, qid := range queueIDs {
		q, err := rl.queues.GetQueue(ctx, qid)
		if err != nil {
			continue
		}
		baseline[qid] = float64(q.BacklogDepth)
	}
	rl.mu.Lock()
	state.PreIncidentBaseline = baseline
	rl.mu.Unlock()
}
