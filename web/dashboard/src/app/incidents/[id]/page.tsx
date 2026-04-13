"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { StatsCardSkeleton } from "@/components/LoadingSkeleton";
import { fetchIncident, fetchQueue } from "@/lib/api";
import { formatDateTime, formatPercent } from "@/lib/format";

export default function IncidentDetailPage({ params }: { params: { id: string } }) {
  const incidentQuery = useQuery({ queryKey: ["incident", params.id], queryFn: () => fetchIncident(params.id) });
  const queuesQuery = useQuery({
    queryKey: ["incident-queues", params.id],
    enabled: Boolean(incidentQuery.data?.data.queue_ids.length),
    queryFn: async () => {
      const queueIds = incidentQuery.data?.data.queue_ids ?? [];
      const results = await Promise.allSettled(queueIds.map((queueId) => fetchQueue(queueId)));
      return results.flatMap((result) => (result.status === "fulfilled" ? [result.value.data] : []));
    },
  });

  if (incidentQuery.isLoading) {
    return (
      <div className="space-y-6">
        <StatsCardSkeleton />
        <StatsCardSkeleton />
      </div>
    );
  }

  if (incidentQuery.isError || !incidentQuery.data) {
    return <ErrorState title="Incident unavailable" description={(incidentQuery.error as Error)?.message} onRetry={() => incidentQuery.refetch()} />;
  }

  const incident = incidentQuery.data.data;
  const affectedQueues = queuesQuery.data ?? [];

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <Link href="/incidents" className="text-sm font-medium text-cyan-300 hover:text-cyan-200">
            ← Back to incidents
          </Link>
          <h1 className="mt-3 text-3xl font-semibold text-white">{incident.type ?? incident.inc_type}</h1>
          <p className="mt-2 text-sm text-slate-400">{incident.id}</p>
        </div>
        <div className="flex items-center gap-3">
          <StatusBadge value={incident.severity} variant="severity" />
          <StatusBadge value={incident.status} />
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="First seen" value={formatDateTime(incident.first_seen_at)} hint="Initial detection timestamp" tone="danger" />
        <StatsCard label="Resolved" value={formatDateTime(incident.resolved_at)} hint="Resolution time when available" tone={incident.status === "resolved" ? "success" : "default"} />
        <StatsCard label="Affected queues" value={incident.queue_ids.length} hint="Queues linked to this incident" tone="warning" />
        <StatsCard label="Findings" value={incident.findings.length} hint="Evidence points in the incident record" tone="info" />
      </div>

      <div className="grid gap-6 xl:grid-cols-[1.05fr_0.95fr]">
        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Findings</p>
          <h2 className="mt-2 text-xl font-semibold text-white">Evidence summary</h2>
          <div className="mt-6 space-y-4">
            {incident.findings.length === 0 ? (
              <EmptyState title="No findings recorded" description="This incident currently has no structured findings attached." />
            ) : (
              incident.findings.map((finding, index) => (
                <div key={`${finding.summary}-${index}`} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
                    <div>
                      <p className="font-semibold text-white">{finding.summary}</p>
                      <div className="mt-3 flex flex-wrap gap-2">
                        {finding.evidence_refs.map((reference) => (
                          <span key={reference} className="rounded-full border border-slate-700 bg-slate-900 px-2.5 py-1 text-xs text-slate-300">
                            {reference}
                          </span>
                        ))}
                      </div>
                    </div>
                    <div className="w-full max-w-40">
                      <p className="text-right text-sm text-slate-400">Confidence {formatPercent(finding.confidence, 0)}</p>
                      <div className="mt-2 h-2 rounded-full bg-slate-800">
                        <div className="h-2 rounded-full bg-cyan-400" style={{ width: `${Math.min(100, Math.max(finding.confidence * 100, 0))}%` }} />
                      </div>
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>
        </section>

        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Affected queues</p>
          <h2 className="mt-2 text-xl font-semibold text-white">Impact surface</h2>
          <div className="mt-6 space-y-3">
            {incident.queue_ids.length === 0 ? (
              <EmptyState title="No queues linked" description="The incident does not list any impacted queues." />
            ) : affectedQueues.length === 0 && queuesQuery.isLoading ? (
              <StatsCardSkeleton />
            ) : (
              incident.queue_ids.map((queueId) => {
                const queue = affectedQueues.find((candidate) => candidate.id === queueId);

                return (
                  <div key={queueId} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                    <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                      <div>
                        <Link href={`/queues/${queueId}`} className="font-semibold text-white hover:text-cyan-200">
                          {queue?.name ?? queueId}
                        </Link>
                        <p className="mt-1 text-sm text-slate-500">{queue ? `${queue.environment} · ${queue.technology}` : "Queue details unavailable"}</p>
                      </div>
                      {queue ? <StatusBadge value={queue.status} /> : null}
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </section>
      </div>

      <div className="grid gap-6 xl:grid-cols-2">
        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Remediation plans</p>
          <div className="mt-6 space-y-3">
            {(incidentQuery.data.remediations ?? []).length === 0 ? (
              <EmptyState title="No remediation plans" description="No remediation plans have been attached to this incident yet." />
            ) : (
              incidentQuery.data.remediations?.map((plan) => (
                <div key={plan.id} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <p className="font-semibold text-white">{plan.summary}</p>
                      <p className="mt-1 text-sm text-slate-500">Created {formatDateTime(plan.created_at)}</p>
                    </div>
                    <StatusBadge value={plan.status} />
                  </div>
                </div>
              ))
            )}
          </div>
        </section>

        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Audit trail</p>
          <div className="mt-6 space-y-3">
            {(incidentQuery.data.audit ?? []).length === 0 ? (
              <EmptyState title="No audit entries" description="The backend did not return any audit events for this incident." />
            ) : (
              incidentQuery.data.audit?.map((entry) => (
                <div key={entry.id} className="rounded-2xl border border-slate-800 bg-slate-950/50 p-4">
                  <p className="font-semibold text-white">{entry.action}</p>
                  <p className="mt-1 text-sm text-slate-500">{entry.actor} · {formatDateTime(entry.created_at)}</p>
                </div>
              ))
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
