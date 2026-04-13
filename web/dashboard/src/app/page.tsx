"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { StatsCardSkeleton } from "@/components/LoadingSkeleton";
import {
  fetchAdaptersHealth,
  fetchHealth,
  fetchIncidents,
  fetchPolicies,
  fetchQueues,
  fetchWorkers,
} from "@/lib/api";
import { formatNumber, formatPercent } from "@/lib/format";

export default function HomePage() {
  const queuesQuery = useQuery({ queryKey: ["queues", "overview"], queryFn: () => fetchQueues({ limit: 200 }) });
  const incidentsQuery = useQuery({
    queryKey: ["incidents", "overview", "active"],
    queryFn: () => fetchIncidents({ status: "active", limit: 200 }),
  });
  const workersQuery = useQuery({ queryKey: ["workers", "overview"], queryFn: () => fetchWorkers({ limit: 200 }) });
  const policiesQuery = useQuery({ queryKey: ["policies", "overview"], queryFn: fetchPolicies });
  const healthQuery = useQuery({ queryKey: ["health"], queryFn: fetchHealth });
  const adaptersHealthQuery = useQuery({ queryKey: ["adapters-health"], queryFn: fetchAdaptersHealth });

  const queries = [queuesQuery, incidentsQuery, workersQuery, policiesQuery, healthQuery, adaptersHealthQuery];
  const isInitialLoad = queries.every((query) => query.isLoading);
  const hasData = [queuesQuery.data, incidentsQuery.data, workersQuery.data, policiesQuery.data].some(Boolean);

  if (isInitialLoad) {
    return (
      <div className="space-y-6">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Control plane</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">WorkerGraph Overview</h1>
        </div>
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }).map((_, index) => (
            <StatsCardSkeleton key={index} />
          ))}
        </div>
      </div>
    );
  }

  if (!hasData) {
    return <ErrorState onRetry={() => queries.forEach((query) => query.refetch())} />;
  }

  const queues = queuesQuery.data?.data ?? [];
  const incidents = incidentsQuery.data?.data ?? [];
  const workers = workersQuery.data?.workers ?? [];
  const policies = policiesQuery.data ?? [];
  const highestRiskQueue = [...queues].sort((left, right) => right.risk_score - left.risk_score)[0];
  const avgOccupancy = workers.length
    ? workers.reduce((total, worker) => total + worker.occupancy, 0) / workers.length
    : null;
  const adapters = Object.entries(adaptersHealthQuery.data ?? healthQuery.data?.adapters ?? {});
  const healthyAdapters = adapters.filter(([, health]) => health.status === "healthy").length;

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Control plane</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">WorkerGraph Overview</h1>
          <p className="mt-2 max-w-2xl text-sm text-slate-400">
            Monitor queue risk, worker capacity, and incidents in one dark-mode operations console.
          </p>
        </div>
        <div className="panel flex items-center gap-3 px-4 py-3">
          <div>
            <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">API status</p>
            <p className="mt-1 text-sm text-slate-300">{healthQuery.data?.status ? "Backend reachable" : "Status unavailable"}</p>
          </div>
          <StatusBadge value={healthQuery.data?.status ?? (healthQuery.isError ? "offline" : "pending")} />
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Total queues" value={queuesQuery.data?.meta?.count ?? queues.length} hint="All tracked queue pipelines" tone="info" />
        <StatsCard label="Active incidents" value={incidentsQuery.data?.meta?.count ?? incidents.length} hint="Incidents requiring attention" tone={incidents.length ? "danger" : "success"} />
        <StatsCard label="Total workers" value={workersQuery.data?.meta?.count ?? workers.length} hint="Registered worker processes" tone="default" />
        <StatsCard label="Policies" value={policies.length} hint="Active operating guardrails" tone="warning" />
      </div>

      <div className="grid gap-6 xl:grid-cols-[1.35fr_0.95fr]">
        <section className="panel p-6">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Operational highlights</p>
              <h2 className="mt-2 text-xl font-semibold text-white">What needs attention now</h2>
            </div>
            <Link href="/queues" className="text-sm font-medium text-cyan-300 hover:text-cyan-200">
              View queues →
            </Link>
          </div>

          <div className="mt-6 grid gap-4 md:grid-cols-3">
            <div className="rounded-2xl border border-slate-800 bg-slate-950/60 p-4">
              <p className="text-sm text-slate-400">Highest risk queue</p>
              <p className="mt-2 text-lg font-semibold text-white">{highestRiskQueue?.name ?? "—"}</p>
              <p className="mt-1 text-sm text-slate-500">{highestRiskQueue ? `${Math.round(highestRiskQueue.risk_score)}/100 risk score` : "No queue data available"}</p>
            </div>
            <div className="rounded-2xl border border-slate-800 bg-slate-950/60 p-4">
              <p className="text-sm text-slate-400">Average worker occupancy</p>
              <p className="mt-2 text-lg font-semibold text-white">{formatPercent(avgOccupancy, 0)}</p>
              <p className="mt-1 text-sm text-slate-500">Based on currently reporting workers</p>
            </div>
            <div className="rounded-2xl border border-slate-800 bg-slate-950/60 p-4">
              <p className="text-sm text-slate-400">Healthy adapters</p>
              <p className="mt-2 text-lg font-semibold text-white">
                {healthyAdapters}/{adapters.length || "—"}
              </p>
              <p className="mt-1 text-sm text-slate-500">Connectivity across ingestion adapters</p>
            </div>
          </div>

          <div className="mt-6 space-y-3">
            {queues.slice(0, 4).map((queue) => (
              <div key={queue.id} className="flex flex-col gap-3 rounded-2xl border border-slate-800 bg-slate-950/40 p-4 md:flex-row md:items-center md:justify-between">
                <div>
                  <Link href={`/queues/${queue.id}`} className="text-sm font-semibold text-white hover:text-cyan-200">
                    {queue.name}
                  </Link>
                  <p className="mt-1 text-sm text-slate-500">
                    {queue.environment} · {queue.technology} · backlog {formatNumber(queue.backlog_depth)}
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <StatusBadge value={queue.status} />
                  <div className="text-right text-sm text-slate-300">
                    <div>{Math.round(queue.risk_score)}/100 risk</div>
                    <div className="text-slate-500">Retry {formatPercent(queue.retry_rate, 1)}</div>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </section>

        <section className="panel p-6">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Platform health</p>
          <h2 className="mt-2 text-xl font-semibold text-white">Service checks</h2>

          <div className="mt-6 space-y-3">
            <div className="rounded-2xl border border-slate-800 bg-slate-950/60 p-4">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <p className="text-sm font-semibold text-white">REST API</p>
                  <p className="mt-1 text-sm text-slate-500">{healthQuery.data?.generated_at ?? "No recent heartbeat"}</p>
                </div>
                <StatusBadge value={healthQuery.data?.status ?? (healthQuery.isError ? "offline" : "pending")} />
              </div>
            </div>

            {adapters.length === 0 ? (
              <div className="rounded-2xl border border-dashed border-slate-700 bg-slate-950/60 p-4 text-sm text-slate-400">
                Adapter health data is not available.
              </div>
            ) : (
              adapters.map(([name, health]) => (
                <div key={name} className="rounded-2xl border border-slate-800 bg-slate-950/60 p-4">
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <p className="text-sm font-semibold capitalize text-white">{name}</p>
                      <p className="mt-1 text-sm text-slate-500">{health.message ?? "No adapter message reported"}</p>
                    </div>
                    <StatusBadge value={health.status ?? "unknown"} />
                  </div>
                </div>
              ))
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
