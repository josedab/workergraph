"use client";

import { cn } from "@/lib/format";
import { formatDuration, formatNumber, formatPercent } from "@/lib/format";
import type { Queue } from "@/lib/api";
import type { SSEEvent } from "@/lib/useSSE";

interface QueueHealthGridProps {
  queues: Queue[];
  sseEvents?: SSEEvent[];
  className?: string;
}

function healthColor(queue: Queue): { border: string; bg: string; dot: string; label: string } {
  if (queue.status === "stalled" || queue.risk_score > 70) {
    return { border: "border-rose-400/30", bg: "bg-rose-500/5", dot: "bg-rose-400", label: "critical" };
  }
  if (queue.status === "degraded" || queue.risk_score >= 30) {
    return { border: "border-amber-400/30", bg: "bg-amber-500/5", dot: "bg-amber-400", label: "warning" };
  }
  return { border: "border-emerald-400/30", bg: "bg-emerald-500/5", dot: "bg-emerald-400", label: "healthy" };
}

function isQueueUpdated(queueId: string, events: SSEEvent[]): boolean {
  return events.some((e) => {
    const data = e.data as Record<string, unknown> | null;
    return data && (data.queue_id === queueId || data.id === queueId);
  });
}

export function QueueHealthGrid({ queues, sseEvents = [], className }: QueueHealthGridProps) {
  if (queues.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-700 p-8 text-center text-sm text-slate-400">
        No queues to display.
      </div>
    );
  }

  return (
    <div className={cn("grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4", className)}>
      {queues.map((queue) => {
        const color = healthColor(queue);
        const recentUpdate = isQueueUpdated(queue.id, sseEvents.slice(0, 20));

        return (
          <div
            key={queue.id}
            className={cn(
              "rounded-2xl border p-4 transition",
              color.border,
              color.bg,
              recentUpdate && "ring-1 ring-cyan-400/40",
            )}
          >
            <div className="flex items-center justify-between">
              <h3 className="truncate text-sm font-semibold text-white">{queue.name}</h3>
              <span className="flex items-center gap-1.5">
                {recentUpdate && (
                  <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-cyan-400" title="Live update" />
                )}
                <span className={cn("h-2 w-2 rounded-full", color.dot)} title={color.label} />
              </span>
            </div>

            <div className="mt-3 space-y-1.5 text-xs text-slate-400">
              <div className="flex justify-between">
                <span>Backlog</span>
                <span className="font-medium text-slate-200">{formatNumber(queue.backlog_depth)}</span>
              </div>
              <div className="flex justify-between">
                <span>Retry rate</span>
                <span className="font-medium text-slate-200">{formatPercent(queue.retry_rate, 1)}</span>
              </div>
              <div className="flex justify-between">
                <span>Drain ETA</span>
                <span className="font-medium text-slate-200">{formatDuration(queue.drain_eta_seconds)}</span>
              </div>
              <div className="flex justify-between">
                <span>Risk</span>
                <span className="font-medium text-slate-200">{Math.round(queue.risk_score)}/100</span>
              </div>
            </div>

            <div className="mt-3 flex items-center gap-2">
              <span className="text-[10px] uppercase tracking-wider text-slate-500">
                {queue.environment}
              </span>
              <span className="text-slate-700">·</span>
              <span className="text-[10px] uppercase tracking-wider text-slate-500">
                {queue.technology}
              </span>
            </div>
          </div>
        );
      })}
    </div>
  );
}
