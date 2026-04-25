"use client";

import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardHeader, CardTitle } from "@/components/ui/Card";
import { EmptyState } from "@/components/EmptyState";
import { Skeleton } from "@/components/LoadingSkeleton";
import { fetchTrace, fetchTraces } from "@/lib/api";
import type { Transaction } from "@/lib/api";
import { cn, formatDateTime } from "@/lib/format";

function spanStatusVariant(status: string): "success" | "danger" | "warning" | "default" {
  if (status === "completed" || status === "success") return "success";
  if (status === "failed" || status === "error") return "danger";
  if (status === "running" || status === "pending") return "warning";
  return "default";
}

function spanColor(status: string): string {
  if (status === "completed" || status === "success") return "#34d399";
  if (status === "failed" || status === "error") return "#f87171";
  if (status === "running" || status === "pending") return "#fbbf24";
  return "#94a3b8";
}

function TraceTimeline({ trace }: { trace: Transaction }) {
  const spans = trace.spans ?? [];
  if (spans.length === 0) {
    return <p className="text-sm text-slate-400">No spans in this trace.</p>;
  }

  const earliest = Math.min(...spans.map((s) => new Date(s.started_at).getTime()));
  const latest = Math.max(
    ...spans.map((s) => (s.ended_at ? new Date(s.ended_at).getTime() : Date.now())),
  );
  const totalMs = Math.max(latest - earliest, 1);

  return (
    <div className="space-y-2">
      {spans.map((span) => {
        const start = new Date(span.started_at).getTime();
        const end = span.ended_at ? new Date(span.ended_at).getTime() : Date.now();
        const leftPct = ((start - earliest) / totalMs) * 100;
        const widthPct = Math.max(((end - start) / totalMs) * 100, 1);

        return (
          <div key={span.span_id} className="flex items-center gap-3">
            <div className="w-24 flex-shrink-0 truncate text-xs text-slate-400" title={span.queue_id}>
              {span.queue_id.slice(0, 12)}
            </div>
            <div className="relative h-6 flex-1 rounded bg-slate-800">
              <div
                className="absolute top-0.5 bottom-0.5 rounded"
                style={{
                  left: `${leftPct}%`,
                  width: `${widthPct}%`,
                  backgroundColor: spanColor(span.status),
                  opacity: 0.7,
                }}
              />
            </div>
            <Badge variant={spanStatusVariant(span.status)} className="flex-shrink-0">
              {span.status}
            </Badge>
            <span className="w-16 flex-shrink-0 text-right text-xs text-slate-500">
              {span.duration_ms != null ? `${span.duration_ms}ms` : "—"}
            </span>
          </div>
        );
      })}
    </div>
  );
}

export default function TracesPage() {
  const [correlationId, setCorrelationId] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);

  const tracesQuery = useQuery({
    queryKey: ["traces"],
    queryFn: () => fetchTraces(50),
  });

  const traceQuery = useQuery({
    queryKey: ["trace", selectedId],
    queryFn: () => fetchTrace(selectedId!),
    enabled: !!selectedId,
  });

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    if (correlationId.trim()) {
      setSelectedId(correlationId.trim());
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.2em] text-cyan-300">Observability</p>
        <h1 className="mt-2 text-3xl font-semibold text-white">Transaction Traces</h1>
        <p className="mt-2 max-w-2xl text-sm text-slate-400">
          Trace cross-queue transactions by correlation ID to understand end-to-end processing.
        </p>
      </div>

      {/* Search */}
      <Card>
        <form onSubmit={handleSearch} className="flex flex-col gap-3 sm:flex-row">
          <input
            type="text"
            placeholder="Enter correlation ID…"
            value={correlationId}
            onChange={(e) => setCorrelationId(e.target.value)}
            className="input-select flex-1"
            aria-label="Correlation ID"
          />
          <Button type="submit" variant="primary" disabled={!correlationId.trim()}>
            Lookup trace
          </Button>
        </form>
      </Card>

      {/* Trace detail */}
      {selectedId && (
        <Card>
          <CardHeader>
            <CardTitle>Trace: {selectedId}</CardTitle>
          </CardHeader>

          {traceQuery.isLoading && <Skeleton className="h-24 w-full" />}

          {traceQuery.isError && (
            <p className="text-sm text-rose-400">
              Failed to load trace. {traceQuery.error instanceof Error ? traceQuery.error.message : ""}
            </p>
          )}

          {traceQuery.data && (
            <div className="space-y-4">
              <div className="flex flex-wrap gap-3 text-sm">
                <Badge variant={spanStatusVariant(traceQuery.data.status)}>
                  {traceQuery.data.status}
                </Badge>
                <span className="text-slate-400">
                  Started {formatDateTime(traceQuery.data.started_at)}
                </span>
                {traceQuery.data.total_duration_ms != null && (
                  <span className="text-slate-400">
                    Duration: {traceQuery.data.total_duration_ms}ms
                  </span>
                )}
              </div>
              <TraceTimeline trace={traceQuery.data} />
            </div>
          )}
        </Card>
      )}

      {/* Recent traces list */}
      <Card>
        <CardHeader>
          <CardTitle>Recent Correlation IDs</CardTitle>
        </CardHeader>

        {tracesQuery.isLoading && <Skeleton className="h-24 w-full" />}

        {tracesQuery.isError && (
          <p className="text-sm text-rose-400">Failed to load traces list.</p>
        )}

        {tracesQuery.data && tracesQuery.data.length === 0 && (
          <EmptyState title="No traces" description="No traces found." />
        )}

        {tracesQuery.data && tracesQuery.data.length > 0 && (
          <div className="space-y-1">
            {tracesQuery.data.map((id) => (
              <button
                key={id}
                onClick={() => {
                  setSelectedId(id);
                  setCorrelationId(id);
                }}
                className={cn(
                  "w-full rounded-xl px-3 py-2 text-left text-sm font-mono transition",
                  selectedId === id
                    ? "bg-cyan-500/10 text-cyan-300"
                    : "text-slate-300 hover:bg-slate-800",
                )}
              >
                {id}
              </button>
            ))}
          </div>
        )}
      </Card>
    </div>
  );
}
