"use client";

import { useQuery } from "@tanstack/react-query";

import { DataTable, type DataTableColumn } from "@/components/DataTable";
import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { TableSkeleton } from "@/components/LoadingSkeleton";
import { Worker, fetchWorkers } from "@/lib/api";
import { cn, formatDateTime, formatPercent, occupancyTone } from "@/lib/format";

function OccupancyIndicator({ value }: { value: number }) {
  return (
    <div className="space-y-2">
      <div className="text-xs text-slate-400">{formatPercent(value, 0)}</div>
      <div className="h-2 rounded-full bg-slate-800">
        <div className={cn("h-2 rounded-full", occupancyTone(value))} style={{ width: `${Math.min(100, Math.max(value * 100, 0))}%` }} />
      </div>
    </div>
  );
}

export default function WorkersPage() {
  const workersQuery = useQuery({ queryKey: ["workers", "list"], queryFn: () => fetchWorkers({ limit: 200 }) });

  if (workersQuery.isLoading) {
    return (
      <div className="space-y-6">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Workers</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">Worker capacity</h1>
        </div>
        <TableSkeleton rows={7} columns={8} />
      </div>
    );
  }

  if (workersQuery.isError) {
    return <ErrorState description={(workersQuery.error as Error).message} onRetry={() => workersQuery.refetch()} />;
  }

  const workers = workersQuery.data?.workers ?? [];
  const pools = workersQuery.data?.pools ?? [];
  const busyWorkers = workers.filter((worker) => worker.status === "busy").length;
  const avgOccupancy = workers.length
    ? workers.reduce((total, worker) => total + worker.occupancy, 0) / workers.length
    : 0;

  const columns: Array<DataTableColumn<Worker>> = [
    {
      key: "id",
      header: "ID",
      accessor: "id",
      render: (worker) => (
        <div>
          <div className="font-semibold text-white">{worker.id}</div>
          <div className="mt-1 text-xs text-slate-500">{worker.workspace_id}</div>
        </div>
      ),
    },
    { key: "pool_id", header: "Pool", accessor: "pool_id" },
    { key: "technology", header: "Technology", accessor: "technology" },
    { key: "host", header: "Host", accessor: "host" },
    { key: "region", header: "Region", accessor: "region" },
    {
      key: "status",
      header: "Status",
      accessor: "status",
      render: (worker) => <StatusBadge value={worker.status} />,
    },
    {
      key: "occupancy",
      header: "Occupancy",
      accessor: "occupancy",
      sortValue: (worker) => worker.occupancy,
      render: (worker) => <OccupancyIndicator value={worker.occupancy} />,
    },
    {
      key: "last_heartbeat_at",
      header: "Last heartbeat",
      accessor: "last_heartbeat_at",
      render: (worker) => formatDateTime(worker.last_heartbeat_at),
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Workers</p>
        <h1 className="mt-2 text-3xl font-semibold text-white">Worker capacity</h1>
        <p className="mt-2 text-sm text-slate-400">See busy pools, regional distribution, and saturation across worker fleets.</p>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Active workers" value={workers.length} hint="Workers reporting to WorkerGraph" tone="info" />
        <StatsCard label="Busy workers" value={busyWorkers} hint="Workers currently processing jobs" tone={busyWorkers ? "warning" : "success"} />
        <StatsCard label="Average occupancy" value={formatPercent(avgOccupancy, 0)} hint="Mean utilization across workers" tone="default" />
        <StatsCard label="Pools" value={pools.length} hint="Associated worker pools" tone="success" />
      </div>

      <DataTable
        columns={columns}
        data={workers}
        defaultSort={{ key: "occupancy", direction: "desc" }}
        emptyState={<EmptyState title="No workers found" description="Worker inventory will appear here when adapters report live workers." />}
      />
    </div>
  );
}
