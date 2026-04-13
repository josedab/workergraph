"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { StatsCardSkeleton, TableSkeleton } from "@/components/LoadingSkeleton";
import { fetchIncidents, fetchPolicies, fetchQueue } from "@/lib/api";
import { formatDateTime, formatDuration, formatNumber, formatPercent } from "@/lib/format";

export default function QueueDetailPage({ params }: { params: { id: string } }) {
  const queueQuery = useQuery({ queryKey: ["queue", params.id], queryFn: () => fetchQueue(params.id) });
  const incidentsQuery = useQuery({
    queryKey: ["queue-incidents", params.id],
    queryFn: () => fetchIncidents({ queue_id: params.id, limit: 50 }),
  });
  const policiesQuery = useQuery({
    queryKey: ["queue-policies", params.id],
    enabled: Boolean(queueQuery.data?.data.policy_ids?.length) && !(queueQuery.data?.policies?.length ?? 0),
    queryFn: async () => {
      const policies = await fetchPolicies();
      const policyIds = new Set(queueQuery.data?.data.policy_ids ?? []);
      return policies.filter((policy) => policyIds.has(policy.id));
    },
  });

  if (queueQuery.isLoading) {
    return (
      <div className="space-y-6">
        <StatsCardSkeleton />
        <TableSkeleton rows={4} columns={3} />
      </div>
    );
  }

  if (queueQuery.isError || !queueQuery.data) {
    return <ErrorState title="Queue unavailable" description={(queueQuery.error as Error)?.message} onRetry={() => queueQuery.refetch()} />;
  }

  const queue = queueQuery.data.data;
  const policies = queueQuery.data.policies ?? policiesQuery.data ?? [];
  const incidents = incidentsQuery.data?.data ?? [];
  const metadataEntries = Object.entries(queue.source_metadata ?? {});

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <Link href="/queues" className="text-sm font-medium text-cyan-300 hover:text-cyan-200">
            ← Back to queues
          </Link>
          <h1 className="mt-3 text-3xl font-semibold text-white">{queue.name}</h1>
          <p className="mt-2 text-sm text-slate-400">{queue.id}</p>
        </div>
        <div className="flex items-center gap-3">
          <StatusBadge value={queue.status} />
          <StatusBadge value={queue.environment} variant="neutral" />
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Risk score" value={`${Math.round(queue.risk_score)}/100`} hint="Current queue risk" tone={queue.risk_score > 70 ? "danger" : queue.risk_score >= 30 ? "warning" : "success"} />
        <StatsCard label="Backlog" value={formatNumber(queue.backlog_depth)} hint="Queued work items" tone="info" />
        <StatsCard label="Retry rate" value={formatPercent(queue.retry_rate, 1)} hint="Recent retry activity" tone="warning" />
        <StatsCard label="Drain ETA" value={formatDuration(queue.drain_eta_seconds)} hint="Time to empty backlog" tone="default" />
      </div>

      <div className="grid gap-6 xl:grid-cols-[1.1fr_0.9fr]">
        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Queue profile</p>
          <dl className="mt-6 grid gap-4 sm:grid-cols-2">
            <div>
              <dt className="text-sm text-slate-500">Technology</dt>
              <dd className="mt-1 text-sm font-medium text-white">{queue.technology}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Environment</dt>
              <dd className="mt-1 text-sm font-medium text-white">{queue.environment}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Owner</dt>
              <dd className="mt-1 text-sm font-medium text-white">{queueQuery.data.owner?.team_name ?? queue.owner_id ?? "Unassigned"}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Workspace</dt>
              <dd className="mt-1 text-sm font-medium text-white">{queue.workspace_id}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Created</dt>
              <dd className="mt-1 text-sm font-medium text-white">{formatDateTime(queue.created_at)}</dd>
            </div>
            <div>
              <dt className="text-sm text-slate-500">Updated</dt>
              <dd className="mt-1 text-sm font-medium text-white">{formatDateTime(queue.updated_at)}</dd>
            </div>
          </dl>
        </section>

        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Policies</p>
          <h2 className="mt-2 text-xl font-semibold text-white">Applied guardrails</h2>
          <div className="mt-6 space-y-3">
            {policiesQuery.isLoading && !queueQuery.data.policies?.length ? (
              <TableSkeleton rows={2} columns={2} />
            ) : policies.length === 0 ? (
              <EmptyState title="No linked policies" description="This queue does not currently advertise any remediation or approval policies." />
            ) : (
              policies.map((policy) => (
                <div key={policy.id} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-start justify-between gap-4">
                    <div>
                      <p className="font-semibold text-white">{policy.action_type}</p>
                      <p className="mt-1 text-sm text-slate-500">{policy.scope}</p>
                    </div>
                    <StatusBadge value={policy.approval_mode} variant="neutral" />
                  </div>
                  <p className="mt-3 text-sm text-slate-400">Max batch size: {formatNumber(policy.max_batch_size)}</p>
                </div>
              ))
            )}
          </div>
        </section>
      </div>

      <section className="panel p-6">
        <div className="flex items-center justify-between">
          <div>
            <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Related incidents</p>
            <h2 className="mt-2 text-xl font-semibold text-white">Incident activity</h2>
          </div>
        </div>
        <div className="mt-6 space-y-3">
          {incidentsQuery.isLoading ? (
            <TableSkeleton rows={3} columns={4} />
          ) : incidentsQuery.isError ? (
            <ErrorState title="Incident data unavailable" description={(incidentsQuery.error as Error).message} onRetry={() => incidentsQuery.refetch()} />
          ) : incidents.length === 0 ? (
            <EmptyState title="No incidents linked" description="No incidents currently reference this queue." />
          ) : (
            incidents.map((incident) => (
              <div key={incident.id} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                  <div>
                    <Link href={`/incidents/${incident.id}`} className="font-semibold text-white hover:text-cyan-200">
                      {incident.type ?? incident.inc_type}
                    </Link>
                    <p className="mt-1 text-sm text-slate-500">{incident.id}</p>
                  </div>
                  <div className="flex items-center gap-3">
                    <StatusBadge value={incident.severity} variant="severity" />
                    <StatusBadge value={incident.status} />
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </section>

      <section className="panel p-6">
        <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Source metadata</p>
        <div className="mt-6">
          {metadataEntries.length === 0 ? (
            <EmptyState title="No source metadata" description="The backend did not return any adapter-specific metadata for this queue." />
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              {metadataEntries.map(([key, value]) => (
                <div key={key} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                  <p className="text-sm text-slate-500">{key}</p>
                  <p className="mt-2 break-all text-sm text-white">{typeof value === "string" ? value : JSON.stringify(value)}</p>
                </div>
              ))}
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
