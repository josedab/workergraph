"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";

import { DataTable, type DataTableColumn } from "@/components/DataTable";
import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { TableSkeleton } from "@/components/LoadingSkeleton";
import { Queue, fetchQueues } from "@/lib/api";
import { cn, formatDuration, formatNumber, formatPercent, riskTone } from "@/lib/format";

function RiskIndicator({ score }: { score: number }) {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-3 text-xs text-slate-400">
        <span>{Math.round(score)}</span>
        <span>/100</span>
      </div>
      <div className="h-2 rounded-full bg-slate-800">
        <div className={cn("h-2 rounded-full", riskTone(score))} style={{ width: `${Math.min(100, Math.max(score, 0))}%` }} />
      </div>
    </div>
  );
}

export default function QueuesPage() {
  const queuesQuery = useQuery({ queryKey: ["queues", "list"], queryFn: () => fetchQueues({ limit: 200 }) });

  if (queuesQuery.isLoading) {
    return (
      <div className="space-y-6">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Queues</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">Queue fleet</h1>
        </div>
        <TableSkeleton rows={7} columns={8} />
      </div>
    );
  }

  if (queuesQuery.isError) {
    return <ErrorState description={(queuesQuery.error as Error).message} onRetry={() => queuesQuery.refetch()} />;
  }

  const queues = queuesQuery.data?.data ?? [];
  const degradedQueues = queues.filter((queue) => queue.status === "degraded").length;
  const stalledQueues = queues.filter((queue) => queue.status === "stalled").length;
  const averageRisk = queues.length
    ? queues.reduce((total, queue) => total + queue.risk_score, 0) / queues.length
    : 0;

  const columns: Array<DataTableColumn<Queue>> = [
    {
      key: "name",
      header: "Name",
      accessor: "name",
      render: (queue) => (
        <div>
          <Link href={`/queues/${queue.id}`} className="font-semibold text-white hover:text-cyan-200">
            {queue.name}
          </Link>
          <p className="mt-1 text-xs text-slate-500">{queue.id}</p>
        </div>
      ),
    },
    { key: "technology", header: "Technology", accessor: "technology" },
    { key: "environment", header: "Environment", accessor: "environment" },
    {
      key: "status",
      header: "Status",
      accessor: "status",
      render: (queue) => <StatusBadge value={queue.status} />,
    },
    {
      key: "risk_score",
      header: "Risk score",
      accessor: "risk_score",
      sortValue: (queue) => queue.risk_score,
      render: (queue) => <RiskIndicator score={queue.risk_score} />,
    },
    {
      key: "backlog_depth",
      header: "Backlog",
      accessor: "backlog_depth",
      sortValue: (queue) => queue.backlog_depth,
      render: (queue) => formatNumber(queue.backlog_depth),
    },
    {
      key: "retry_rate",
      header: "Retry rate",
      accessor: "retry_rate",
      sortValue: (queue) => queue.retry_rate,
      render: (queue) => formatPercent(queue.retry_rate, 1),
    },
    {
      key: "drain_eta_seconds",
      header: "Drain ETA",
      accessor: "drain_eta_seconds",
      sortValue: (queue) => queue.drain_eta_seconds,
      render: (queue) => formatDuration(queue.drain_eta_seconds),
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Queues</p>
        <h1 className="mt-2 text-3xl font-semibold text-white">Queue fleet</h1>
        <p className="mt-2 text-sm text-slate-400">Track backlog pressure, retry storms, and queue drain time across environments.</p>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Tracked queues" value={queuesQuery.data?.meta?.count ?? queues.length} hint="All visible queues" tone="info" />
        <StatsCard label="Degraded" value={degradedQueues} hint="Queues showing elevated risk" tone={degradedQueues ? "warning" : "success"} />
        <StatsCard label="Stalled" value={stalledQueues} hint="Queues requiring intervention" tone={stalledQueues ? "danger" : "success"} />
        <StatsCard label="Average risk" value={`${Math.round(averageRisk)}/100`} hint="Aggregate fleet risk score" tone="default" />
      </div>

      <DataTable
        columns={columns}
        data={queues}
        defaultSort={{ key: "risk_score", direction: "desc" }}
        emptyState={<EmptyState title="No queues found" description="When queue inventory is available, it will appear here automatically." />}
      />
    </div>
  );
}
