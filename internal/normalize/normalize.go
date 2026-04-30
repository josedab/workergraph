// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

// Package normalize transforms raw adapter envelopes into canonical domain entities.
package normalize

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/workergraph/workergraph/internal/domain"
	storepkg "github.com/workergraph/workergraph/internal/store"
)

// Normalizer transforms raw adapter Envelopes into canonical domain entities
// (Queue, Job, Attempt, Worker) and upserts them into the corresponding stores.
type Normalizer struct {
	queues   storepkg.QueueStore
	jobs     storepkg.JobStore
	attempts storepkg.AttemptStore
	workers  storepkg.WorkerStore
}

// New creates a Normalizer backed by the given entity stores.
func New(queues storepkg.QueueStore, jobs storepkg.JobStore, attempts storepkg.AttemptStore, workers storepkg.WorkerStore) *Normalizer {
	return &Normalizer{queues: queues, jobs: jobs, attempts: attempts, workers: workers}
}

// Process routes an envelope to the correct entity processor based on
// EntityType and upserts the resulting domain object into its store.
func (n *Normalizer) Process(ctx context.Context, envelope domain.Envelope) error {
	switch envelope.EntityType {
	case "queue":
		if n.queues == nil {
			return fmt.Errorf("normalize: queue store is nil")
		}
		return n.processQueue(ctx, envelope)
	case "job":
		if n.jobs == nil {
			return fmt.Errorf("normalize: job store is nil")
		}
		return n.processJob(ctx, envelope)
	case "attempt":
		if n.attempts == nil {
			return fmt.Errorf("normalize: attempt store is nil")
		}
		return n.processAttempt(ctx, envelope)
	case "worker":
		if n.workers == nil {
			return fmt.Errorf("normalize: worker store is nil")
		}
		return n.processWorker(ctx, envelope)
	default:
		slog.Warn("normalize: unknown entity type", "type", envelope.EntityType)
		return nil
	}
}

func (n *Normalizer) processQueue(ctx context.Context, envelope domain.Envelope) error {
	existing, err := n.queues.GetQueue(ctx, envelope.EntityID)
	if err != nil && !errors.Is(err, storepkg.ErrNotFound) {
		return err
	}

	now := envelopeTime(envelope)
	queue := domain.Queue{
		ID:              firstString(envelope.EntityID, envelope.Normalized.QueueID),
		WorkspaceID:     firstString(envelope.WorkspaceID, existing.WorkspaceID),
		Name:            firstString(stringMeta(envelope.SourceMetadata, "name", "queue_name", "queue"), existing.Name, envelope.EntityID),
		Technology:      firstTechnology(envelope.Source.Technology, existing.Technology),
		Environment:     firstString(stringMeta(envelope.SourceMetadata, "environment", "env"), existing.Environment, envelope.Source.Cluster),
		Status:          parseQueueStatus(firstString(envelope.Normalized.Status, stringMeta(envelope.SourceMetadata, "status"), string(existing.Status))),
		RiskScore:       firstFloat(floatMeta(envelope.SourceMetadata, "risk_score"), existing.RiskScore),
		BacklogDepth:    firstInt(intMeta(envelope.SourceMetadata, "backlog_depth"), existing.BacklogDepth),
		RetryRate:       firstFloat(floatMeta(envelope.SourceMetadata, "retry_rate"), existing.RetryRate),
		DrainETASeconds: firstInt(intMeta(envelope.SourceMetadata, "drain_eta_seconds"), existing.DrainETASeconds),
		OwnerID:         firstString(stringMeta(envelope.SourceMetadata, "owner_id"), existing.OwnerID),
		PolicyIDs:       firstStringSlice(stringSliceMeta(envelope.SourceMetadata, "policy_ids"), existing.PolicyIDs),
		SourceMetadata:  cloneMap(envelope.SourceMetadata),
		CreatedAt:       firstTime(existing.CreatedAt, now),
		UpdatedAt:       now,
	}
	if queue.ID == "" {
		return fmt.Errorf("normalize: missing queue id")
	}
	return n.queues.UpsertQueue(ctx, queue)
}

func (n *Normalizer) processJob(ctx context.Context, envelope domain.Envelope) error {
	existing, err := n.jobs.GetJob(ctx, envelope.EntityID)
	if err != nil && !errors.Is(err, storepkg.ErrNotFound) {
		return err
	}

	now := envelopeTime(envelope)
	job := domain.Job{
		ID:                    firstString(envelope.EntityID, envelope.Normalized.JobID),
		WorkspaceID:           firstString(envelope.WorkspaceID, existing.WorkspaceID),
		QueueID:               firstString(envelope.Normalized.QueueID, stringMeta(envelope.SourceMetadata, "queue_id", "queueID"), existing.QueueID),
		JobType:               firstString(stringMeta(envelope.SourceMetadata, "job_type", "type", "name"), existing.JobType),
		Status:                parseJobStatus(firstString(envelope.Normalized.Status, stringMeta(envelope.SourceMetadata, "status"), string(existing.Status), statusFromEventType(envelope.EventType, "job"))),
		CorrelationID:         firstString(stringMeta(envelope.SourceMetadata, "correlation_id"), existing.CorrelationID),
		PayloadClassification: firstString(stringMeta(envelope.SourceMetadata, "payload_classification"), existing.PayloadClassification),
		CreatedAt:             firstTime(existing.CreatedAt, now),
		UpdatedAt:             now,
	}
	if job.ID == "" {
		return fmt.Errorf("normalize: missing job id")
	}
	return n.jobs.UpsertJob(ctx, job)
}

func (n *Normalizer) processAttempt(ctx context.Context, envelope domain.Envelope) error {
	existing, err := n.attempts.GetAttempt(ctx, envelope.EntityID)
	if err != nil && !errors.Is(err, storepkg.ErrNotFound) {
		return err
	}

	now := envelopeTime(envelope)
	attempt := domain.Attempt{
		ID:            firstString(envelope.EntityID, stringMeta(envelope.SourceMetadata, "attempt_id", "attemptID", "id")),
		WorkspaceID:   firstString(envelope.WorkspaceID, existing.WorkspaceID),
		JobID:         firstString(envelope.Normalized.JobID, stringMeta(envelope.SourceMetadata, "job_id", "jobID"), existing.JobID),
		WorkerID:      firstString(envelope.Normalized.WorkerID, stringMeta(envelope.SourceMetadata, "worker_id", "workerID", "hostname"), existing.WorkerID),
		Number:        firstInt(intMeta(envelope.SourceMetadata, "attempt_number", "number", "retry_count"), existing.Number),
		Status:        parseAttemptStatus(firstString(envelope.Normalized.Status, stringMeta(envelope.SourceMetadata, "status"), string(existing.Status), statusFromEventType(envelope.EventType, "attempt"))),
		StartedAt:     firstTime(existing.StartedAt, timeMeta(envelope.SourceMetadata, "started_at"), now),
		EndedAt:       endedAt(existing.EndedAt, envelope.EventType, now),
		FailureReason: firstString(envelope.Normalized.FailureReason, stringMeta(envelope.SourceMetadata, "failure_reason", "error", "error_message"), existing.FailureReason),
		Dependency:    firstString(stringMeta(envelope.SourceMetadata, "dependency"), existing.Dependency),
	}
	if attempt.ID == "" {
		return fmt.Errorf("normalize: missing attempt id")
	}
	return n.attempts.UpsertAttempt(ctx, attempt)
}

func (n *Normalizer) processWorker(ctx context.Context, envelope domain.Envelope) error {
	existing, err := n.workers.GetWorker(ctx, envelope.EntityID)
	if err != nil && !errors.Is(err, storepkg.ErrNotFound) {
		return err
	}

	now := envelopeTime(envelope)
	worker := domain.Worker{
		ID:              firstString(envelope.EntityID, envelope.Normalized.WorkerID),
		WorkspaceID:     firstString(envelope.WorkspaceID, existing.WorkspaceID),
		PoolID:          firstString(stringMeta(envelope.SourceMetadata, "pool_id", "worker_pool_id"), existing.PoolID),
		Technology:      firstTechnology(envelope.Source.Technology, existing.Technology),
		Host:            firstString(stringMeta(envelope.SourceMetadata, "host", "hostname"), existing.Host),
		Region:          firstString(stringMeta(envelope.SourceMetadata, "region"), existing.Region),
		Status:          parseWorkerStatus(firstString(envelope.Normalized.Status, stringMeta(envelope.SourceMetadata, "status"), string(existing.Status))),
		Occupancy:       firstFloat(floatMeta(envelope.SourceMetadata, "occupancy", "worker_occupancy"), existing.Occupancy),
		LastHeartbeatAt: now,
	}
	if worker.ID == "" {
		return fmt.Errorf("normalize: missing worker id")
	}
	return n.workers.UpsertWorker(ctx, worker)
}

func envelopeTime(envelope domain.Envelope) time.Time {
	if !envelope.OccurredAt.IsZero() {
		return envelope.OccurredAt.UTC()
	}
	return time.Now().UTC()
}

func statusFromEventType(eventType, entityType string) string {
	value := strings.ToLower(eventType)
	switch entityType {
	case "job":
		switch {
		case strings.Contains(value, "succeeded") || strings.Contains(value, "completed"):
			return string(domain.JobStatusSucceeded)
		case strings.Contains(value, "failed"):
			return string(domain.JobStatusFailed)
		case strings.Contains(value, "running") || strings.Contains(value, "started"):
			return string(domain.JobStatusRunning)
		case strings.Contains(value, "retry"):
			return string(domain.JobStatusRetrying)
		default:
			return string(domain.JobStatusPending)
		}
	case "attempt":
		switch {
		case strings.Contains(value, "succeeded") || strings.Contains(value, "completed"):
			return string(domain.AttemptStatusSucceeded)
		case strings.Contains(value, "failed"):
			return string(domain.AttemptStatusFailed)
		case strings.Contains(value, "retry"):
			return string(domain.AttemptStatusRetrying)
		default:
			return string(domain.AttemptStatusRunning)
		}
	default:
		return ""
	}
}

func endedAt(existing time.Time, eventType string, fallback time.Time) time.Time {
	if !existing.IsZero() {
		return existing.UTC()
	}
	value := strings.ToLower(eventType)
	if strings.Contains(value, "failed") || strings.Contains(value, "succeeded") || strings.Contains(value, "completed") {
		return fallback.UTC()
	}
	return time.Time{}
}

func parseQueueStatus(raw string) domain.QueueStatus {
	switch domain.QueueStatus(raw) {
	case domain.QueueStatusHealthy, domain.QueueStatusDegraded, domain.QueueStatusStalled:
		return domain.QueueStatus(raw)
	default:
		return domain.QueueStatusUnknown
	}
}

func parseJobStatus(raw string) domain.JobStatus {
	switch domain.JobStatus(raw) {
	case domain.JobStatusPending, domain.JobStatusScheduled, domain.JobStatusRunning, domain.JobStatusBlocked, domain.JobStatusRetrying, domain.JobStatusSucceeded, domain.JobStatusFailed, domain.JobStatusDeadLettered, domain.JobStatusCancelled:
		return domain.JobStatus(raw)
	default:
		return domain.JobStatusUnknownSourceState
	}
}

func parseAttemptStatus(raw string) domain.AttemptStatus {
	switch domain.AttemptStatus(raw) {
	case domain.AttemptStatusRunning, domain.AttemptStatusSucceeded, domain.AttemptStatusFailed, domain.AttemptStatusRetrying:
		return domain.AttemptStatus(raw)
	default:
		return domain.AttemptStatusRunning
	}
}

func parseWorkerStatus(raw string) domain.WorkerStatus {
	switch domain.WorkerStatus(raw) {
	case domain.WorkerStatusIdle, domain.WorkerStatusBusy, domain.WorkerStatusDraining, domain.WorkerStatusOffline:
		return domain.WorkerStatus(raw)
	default:
		return domain.WorkerStatusUnknown
	}
}

func cloneMap(src map[string]interface{}) map[string]interface{} {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func stringMeta(metadata map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		value, ok := metadata[key]
		if !ok {
			continue
		}
		if text, ok := value.(string); ok {
			return text
		}
	}
	return ""
}

func floatMeta(metadata map[string]interface{}, keys ...string) float64 {
	for _, key := range keys {
		value, ok := metadata[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			return typed
		case float32:
			return float64(typed)
		case int:
			return float64(typed)
		case int32:
			return float64(typed)
		case int64:
			return float64(typed)
		}
	}
	return 0
}

func intMeta(metadata map[string]interface{}, keys ...string) int {
	for _, key := range keys {
		value, ok := metadata[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case int:
			return typed
		case int32:
			return int(typed)
		case int64:
			return int(typed)
		case float64:
			return int(typed)
		case float32:
			return int(typed)
		}
	}
	return 0
}

func timeMeta(metadata map[string]interface{}, keys ...string) time.Time {
	for _, key := range keys {
		value, ok := metadata[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case time.Time:
			return typed.UTC()
		case string:
			if parsed, err := time.Parse(time.RFC3339, typed); err == nil {
				return parsed.UTC()
			}
		}
	}
	return time.Time{}
}

func stringSliceMeta(metadata map[string]interface{}, keys ...string) []string {
	for _, key := range keys {
		value, ok := metadata[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case []string:
			return append([]string(nil), typed...)
		case []interface{}:
			items := make([]string, 0, len(typed))
			for _, item := range typed {
				if text, ok := item.(string); ok && text != "" {
					items = append(items, text)
				}
			}
			if len(items) > 0 {
				return items
			}
		}
	}
	return nil
}

func firstString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func firstFloat(values ...float64) float64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func firstInt(values ...int) int {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

func firstTime(values ...time.Time) time.Time {
	for _, value := range values {
		if !value.IsZero() {
			return value.UTC()
		}
	}
	return time.Time{}
}

func firstStringSlice(values ...[]string) []string {
	for _, value := range values {
		if len(value) > 0 {
			return append([]string(nil), value...)
		}
	}
	return nil
}

func firstTechnology(values ...domain.Technology) domain.Technology {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return domain.TechnologyGeneric
}
