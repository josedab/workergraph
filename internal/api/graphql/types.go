// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package graphql

import (
	"math"
	"time"

	gql "github.com/graphql-go/graphql"
	"github.com/workergraph/workergraph/internal/domain"
)

func newOwnerType() *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Owner",
		Description: "Team or individual responsible for a queue.",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Description: "Unique owner identifier.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.ID })},
			"teamName":     {Type: gql.String, Description: "Name of the owning team.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.TeamName })},
			"slackChannel": {Type: gql.String, Description: "Slack channel for notifications.", Resolve: fieldResolver(ownerValue, func(owner domain.Owner) any { return owner.SlackChannel })},
		},
	})
}

func newWorkerType() *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Worker",
		Description: "A worker process that executes jobs.",
		Fields: gql.Fields{
			"id":         {Type: gql.String, Description: "Unique worker identifier.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.ID })},
			"poolID":     {Type: gql.String, Description: "ID of the worker pool this worker belongs to.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.PoolID })},
			"technology": {Type: gql.String, Description: "Worker technology (sidekiq, celery, bullmq).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Technology) })},
			"host":       {Type: gql.String, Description: "Hostname where the worker runs.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Host })},
			"region":     {Type: gql.String, Description: "Deployment region of the worker.", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Region })},
			"status":     {Type: gql.String, Description: "Current status (idle, busy, offline).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return string(worker.Status) })},
			"occupancy":  {Type: gql.Float, Description: "Current occupancy ratio (0.0–1.0).", Resolve: fieldResolver(workerValue, func(worker domain.Worker) any { return worker.Occupancy })},
		},
	})
}

func newAttemptType() *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Attempt",
		Description: "A single execution attempt of a job.",
		Fields: gql.Fields{
			"id":            {Type: gql.String, Description: "Unique attempt identifier.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.ID })},
			"jobID":         {Type: gql.String, Description: "ID of the parent job.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.JobID })},
			"workerID":      {Type: gql.String, Description: "ID of the worker that executed this attempt.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.WorkerID })},
			"number":        {Type: gql.Int, Description: "Attempt number (1-based).", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.Number })},
			"status":        {Type: gql.String, Description: "Attempt status (running, completed, failed).", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return string(attempt.Status) })},
			"failureReason": {Type: gql.String, Description: "Reason for failure, if applicable.", Resolve: fieldResolver(attemptValue, func(attempt domain.Attempt) any { return attempt.FailureReason })},
		},
	})
}

func (s *Server) newQueueType(ownerType, workerType *gql.Object) *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Queue",
		Description: "A job queue managed by a worker pool technology.",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":              {Type: gql.String, Description: "Unique queue identifier.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.ID })},
				"name":            {Type: gql.String, Description: "Human-readable queue name.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Name })},
				"technology":      {Type: gql.String, Description: "Worker technology (sidekiq, celery, bullmq).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Technology) })},
				"environment":     {Type: gql.String, Description: "Deployment environment (e.g. prod, staging).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.Environment })},
				"status":          {Type: gql.String, Description: "Current queue status (healthy, degraded, stalled).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return string(queue.Status) })},
				"riskScore":       {Type: gql.Int, Description: "Computed risk score (0–100).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return int(math.Round(queue.RiskScore)) })},
				"backlogDepth":    {Type: gql.Int, Description: "Number of jobs waiting to be processed.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.BacklogDepth })},
				"retryRate":       {Type: gql.Float, Description: "Ratio of retried jobs (0.0–1.0).", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.RetryRate })},
				"drainETASeconds": {Type: gql.Int, Description: "Estimated seconds to drain the backlog.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.DrainETASeconds })},
				"ownerID":         {Type: gql.String, Description: "ID of the owning team.", Resolve: fieldResolver(queueValue, func(queue domain.Queue) any { return queue.OwnerID })},
				"owner":           {Type: ownerType, Description: "Resolved owner for this queue.", Resolve: s.resolveQueueOwner},
				"workers":         {Type: gql.NewList(workerType), Description: "Workers processing this queue.", Resolve: s.resolveQueueWorkers},
			}
		}),
	})
}

func (s *Server) newJobType(attemptType *gql.Object) *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Job",
		Description: "A unit of work enqueued for processing.",
		Fields: gql.FieldsThunk(func() gql.Fields {
			return gql.Fields{
				"id":                    {Type: gql.String, Description: "Unique job identifier.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.ID })},
				"queueID":               {Type: gql.String, Description: "ID of the queue this job belongs to.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.QueueID })},
				"jobType":               {Type: gql.String, Description: "Application-defined job type.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.JobType })},
				"status":                {Type: gql.String, Description: "Current job status (pending, running, completed, failed).", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return string(job.Status) })},
				"correlationID":         {Type: gql.String, Description: "Correlation ID for tracing across systems.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.CorrelationID })},
				"payloadClassification": {Type: gql.String, Description: "Classification of the job payload.", Resolve: fieldResolver(jobValue, func(job domain.Job) any { return job.PayloadClassification })},
				"attempts":              {Type: gql.NewList(attemptType), Description: "Execution attempts for this job.", Resolve: s.resolveJobAttempts},
			}
		}),
	})
}

func newIncidentType() *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Incident",
		Description: "An automatically detected operational incident.",
		Fields: gql.Fields{
			"id":          {Type: gql.String, Description: "Unique incident identifier.", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.ID })},
			"type":        {Type: gql.String, Description: "Incident type (e.g. backlog_growth, retry_storm).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.IncType) })},
			"severity":    {Type: gql.String, Description: "Severity level (sev1–sev5).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Severity) })},
			"status":      {Type: gql.String, Description: "Current status (active, resolved).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return string(incident.Status) })},
			"queueIDs":    {Type: gql.NewList(gql.String), Description: "IDs of affected queues.", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.QueueIDs })},
			"firstSeenAt": {Type: gql.String, Description: "Timestamp when the incident was first detected (RFC 3339).", Resolve: fieldResolver(incidentValue, func(incident domain.Incident) any { return incident.FirstSeenAt.Format(time.RFC3339) })},
		},
	})
}

func newPolicyType() *gql.Object {
	return gql.NewObject(gql.ObjectConfig{
		Name:        "Policy",
		Description: "An operational policy governing automated actions.",
		Fields: gql.Fields{
			"id":           {Type: gql.String, Description: "Unique policy identifier.", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ID })},
			"actionType":   {Type: gql.String, Description: "Type of action this policy controls.", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.ActionType })},
			"scope":        {Type: gql.String, Description: "Scope of the policy (e.g. queue, global).", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return policy.Scope })},
			"approvalMode": {Type: gql.String, Description: "Approval mode (auto, manual, approval_required).", Resolve: fieldResolver(policyValue, func(policy domain.Policy) any { return string(policy.ApprovalMode) })},
		},
	})
}
