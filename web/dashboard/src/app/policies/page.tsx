"use client";

import { useQuery } from "@tanstack/react-query";

import { DataTable, type DataTableColumn } from "@/components/DataTable";
import { EmptyState } from "@/components/EmptyState";
import { ErrorState } from "@/components/ErrorState";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { TableSkeleton } from "@/components/LoadingSkeleton";
import { Policy, fetchPolicies } from "@/lib/api";
import { formatNumber } from "@/lib/format";

export default function PoliciesPage() {
  const policiesQuery = useQuery({ queryKey: ["policies", "list"], queryFn: fetchPolicies });

  if (policiesQuery.isLoading) {
    return (
      <div className="space-y-6">
        <div>
          <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Policies</p>
          <h1 className="mt-2 text-3xl font-semibold text-white">Policy inventory</h1>
        </div>
        <TableSkeleton rows={6} columns={6} />
      </div>
    );
  }

  if (policiesQuery.isError) {
    return <ErrorState description={(policiesQuery.error as Error).message} onRetry={() => policiesQuery.refetch()} />;
  }

  const policies = policiesQuery.data ?? [];
  const manualApprovals = policies.filter((policy) => policy.approval_mode !== "auto").length;
  const largestBatch = policies.reduce((max, policy) => Math.max(max, policy.max_batch_size), 0);
  const distinctScopes = new Set(policies.map((policy) => policy.scope)).size;

  const columns: Array<DataTableColumn<Policy>> = [
    {
      key: "id",
      header: "ID",
      accessor: "id",
      render: (policy) => (
        <div>
          <div className="font-semibold text-white">{policy.id}</div>
          <div className="mt-1 text-xs text-slate-500">{policy.workspace_id}</div>
        </div>
      ),
    },
    { key: "action_type", header: "Action", accessor: "action_type" },
    { key: "scope", header: "Scope", accessor: "scope" },
    {
      key: "approval_mode",
      header: "Approval mode",
      accessor: "approval_mode",
      render: (policy) => <StatusBadge value={policy.approval_mode} variant="neutral" />,
    },
    {
      key: "max_batch_size",
      header: "Max batch size",
      accessor: "max_batch_size",
      render: (policy) => formatNumber(policy.max_batch_size),
    },
    {
      key: "conditions",
      header: "Conditions",
      sortValue: (policy) => Object.keys(policy.conditions ?? {}).length,
      render: (policy) => {
        const entries = Object.entries(policy.conditions ?? {});
        return entries.length === 0 ? (
          <span className="text-slate-500">None</span>
        ) : (
          <div className="space-y-1">
            {entries.slice(0, 2).map(([key, value]) => (
              <div key={key} className="text-xs text-slate-400">
                <span className="text-slate-500">{key}:</span> {typeof value === "string" ? value : JSON.stringify(value)}
              </div>
            ))}
            {entries.length > 2 ? <div className="text-xs text-slate-500">+{entries.length - 2} more</div> : null}
          </div>
        );
      },
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Policies</p>
        <h1 className="mt-2 text-3xl font-semibold text-white">Policy inventory</h1>
        <p className="mt-2 text-sm text-slate-400">Review remediation guardrails, approval modes, and operational limits enforced by WorkerGraph.</p>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <StatsCard label="Policies" value={policies.length} hint="Configured safeguards" tone="info" />
        <StatsCard label="Manual approvals" value={manualApprovals} hint="Policies requiring oversight" tone="warning" />
        <StatsCard label="Largest batch" value={formatNumber(largestBatch)} hint="Maximum allowed action size" tone="default" />
        <StatsCard label="Scopes" value={distinctScopes} hint="Distinct policy scopes" tone="success" />
      </div>

      <DataTable
        columns={columns}
        data={policies}
        defaultSort={{ key: "action_type", direction: "asc" }}
        emptyState={<EmptyState title="No policies found" description="Policy definitions will appear here when the backend exposes them." />}
      />
    </div>
  );
}
