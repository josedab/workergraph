"use client";

import Link from "next/link";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { DataTable, type DataTableColumn } from "@/components/DataTable";
import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { TableSkeleton } from "@/components/LoadingSkeleton";
import { Incident, fetchIncidents } from "@/lib/api";
import { formatDateTime } from "@/lib/format";

const statusOptions = ["", "active", "resolved"];
const severityOptions = ["", "sev1", "sev2", "sev3", "sev4", "sev5"];

export default function IncidentsPage() {
  const [status, setStatus] = useState("");
  const [severity, setSeverity] = useState("");

  const incidentsQuery = useQuery({
    queryKey: ["incidents", "list", status, severity],
    queryFn: () => fetchIncidents({ status, severity, limit: 200 }),
  });

  if (incidentsQuery.isLoading) {
    return (
      <div className="space-y-6">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Incidents</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">Incident console</h1>
        </div>
        <TableSkeleton rows={7} columns={6} />
      </div>
    );
  }

  if (incidentsQuery.isError) {
    return <ErrorState description={(incidentsQuery.error as Error).message} onRetry={() => incidentsQuery.refetch()} />;
  }

  const incidents = incidentsQuery.data?.data ?? [];
  const activeCount = incidents.filter((incident) => incident.status === "active").length;
  const highSeverityCount = incidents.filter((incident) => ["sev1", "sev2"].includes(incident.severity)).length;
  const resolvedCount = incidents.filter((incident) => incident.status === "resolved").length;

  const columns: Array<DataTableColumn<Incident>> = [
    {
      key: "id",
      header: "ID",
      accessor: "id",
      render: (incident) => (
        <div>
          <Link href={`/incidents/${incident.id}`} className="font-semibold text-white hover:text-cyan-200">
            {incident.id}
          </Link>
          <p className="mt-1 text-xs text-slate-500">{incident.workspace_id}</p>
        </div>
      ),
    },
    {
      key: "type",
      header: "Type",
      sortValue: (incident) => incident.type ?? incident.inc_type ?? "",
      render: (incident) => incident.type ?? incident.inc_type ?? "unknown",
    },
    {
      key: "severity",
      header: "Severity",
      accessor: "severity",
      render: (incident) => <StatusBadge value={incident.severity} variant="severity" />,
    },
    {
      key: "status",
      header: "Status",
      accessor: "status",
      render: (incident) => <StatusBadge value={incident.status} />,
    },
    {
      key: "queues",
      header: "Queues",
      sortValue: (incident) => incident.queue_ids.length,
      render: (incident) => (
        <div className="space-y-1">
          <div>{incident.queue_ids.length} linked</div>
          <div className="text-xs text-slate-500">{incident.queue_ids.slice(0, 2).join(", ") || "—"}</div>
        </div>
      ),
    },
    {
      key: "first_seen_at",
      header: "First seen",
      accessor: "first_seen_at",
      render: (incident) => formatDateTime(incident.first_seen_at),
    },
  ];

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Incidents</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">Incident console</h1>
          <p className="mt-2 text-sm text-slate-400">Filter ongoing incidents by severity and status to focus the response surface.</p>
        </div>

        <div className="flex flex-col gap-3 sm:flex-row">
          <label className="space-y-2 text-sm text-slate-400">
            <span>Status</span>
            <select value={status} onChange={(event) => setStatus(event.target.value)} className="input-select min-w-36">
              {statusOptions.map((option) => (
                <option key={option || "all-statuses"} value={option}>
                  {option || "All statuses"}
                </option>
              ))}
            </select>
          </label>
          <label className="space-y-2 text-sm text-slate-400">
            <span>Severity</span>
            <select value={severity} onChange={(event) => setSeverity(event.target.value)} className="input-select min-w-36">
              {severityOptions.map((option) => (
                <option key={option || "all-severities"} value={option}>
                  {option || "All severities"}
                </option>
              ))}
            </select>
          </label>
        </div>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Matching incidents" value={incidentsQuery.data?.meta?.count ?? incidents.length} hint="Current filter set" tone="info" />
        <StatsCard label="Active" value={activeCount} hint="Still impacting operations" tone={activeCount ? "danger" : "success"} />
        <StatsCard label="Sev1 / Sev2" value={highSeverityCount} hint="Highest urgency incidents" tone={highSeverityCount ? "warning" : "success"} />
        <StatsCard label="Resolved" value={resolvedCount} hint="Recovered incidents in result set" tone="success" />
      </div>

      <DataTable
        columns={columns}
        data={incidents}
        defaultSort={{ key: "first_seen_at", direction: "desc" }}
        emptyState={<EmptyState title="No incidents found" description="Try broadening the filters or wait for new incidents to be detected." />}
      />
    </div>
  );
}
