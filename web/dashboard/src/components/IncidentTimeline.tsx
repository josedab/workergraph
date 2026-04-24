"use client";

import { useMemo, useState } from "react";

import { cn } from "@/lib/format";
import { formatDateTime, formatRelativeTime } from "@/lib/format";
import type { Incident } from "@/lib/api";
import { Badge } from "@/components/ui/Badge";

interface IncidentTimelineProps {
  incidents: Incident[];
  className?: string;
}

const severityVariant: Record<string, "danger" | "warning" | "info" | "default"> = {
  sev1: "danger",
  sev2: "danger",
  sev3: "warning",
  sev4: "info",
  sev5: "default",
};

const statusVariant: Record<string, "danger" | "success" | "warning" | "default"> = {
  active: "danger",
  resolved: "success",
  investigating: "warning",
};

const dotColor: Record<string, string> = {
  sev1: "bg-rose-400 ring-rose-400/30",
  sev2: "bg-orange-400 ring-orange-400/30",
  sev3: "bg-amber-400 ring-amber-400/30",
  sev4: "bg-sky-400 ring-sky-400/30",
  sev5: "bg-slate-400 ring-slate-400/30",
};

export function IncidentTimeline({ incidents, className }: IncidentTimelineProps) {
  const [severityFilter, setSeverityFilter] = useState<string>("all");
  const [statusFilter, setStatusFilter] = useState<string>("all");

  const filtered = useMemo(() => {
    return incidents.filter((inc) => {
      if (severityFilter !== "all" && inc.severity !== severityFilter) return false;
      if (statusFilter !== "all" && inc.status !== statusFilter) return false;
      return true;
    });
  }, [incidents, severityFilter, statusFilter]);

  const severities = useMemo(() => Array.from(new Set(incidents.map((i) => i.severity))).sort(), [incidents]);
  const statuses = useMemo(() => Array.from(new Set(incidents.map((i) => i.status))).sort(), [incidents]);

  return (
    <div className={cn("space-y-4", className)}>
      <div className="flex flex-wrap gap-2">
        <select
          value={severityFilter}
          onChange={(e) => setSeverityFilter(e.target.value)}
          className="input-select"
          aria-label="Filter by severity"
        >
          <option value="all">All severities</option>
          {severities.map((s) => (
            <option key={s} value={s}>{s.toUpperCase()}</option>
          ))}
        </select>
        <select
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="input-select"
          aria-label="Filter by status"
        >
          <option value="all">All statuses</option>
          {statuses.map((s) => (
            <option key={s} value={s}>{s}</option>
          ))}
        </select>
      </div>

      {filtered.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-700 p-8 text-center text-sm text-slate-400">
          No incidents match the current filters.
        </div>
      ) : (
        <div className="relative space-y-0">
          {/* Vertical line */}
          <div className="absolute left-[9px] top-2 bottom-2 w-px bg-slate-800" aria-hidden />

          {filtered.map((incident) => (
            <div key={incident.id} className="relative flex gap-4 pb-6">
              {/* Dot */}
              <div className="relative z-10 mt-1.5 flex-shrink-0">
                <div
                  className={cn(
                    "h-[18px] w-[18px] rounded-full ring-4",
                    dotColor[incident.severity] ?? "bg-slate-400 ring-slate-400/30",
                  )}
                />
              </div>

              {/* Content */}
              <div className="min-w-0 flex-1 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={severityVariant[incident.severity] ?? "default"}>
                    {incident.severity}
                  </Badge>
                  <Badge variant={statusVariant[incident.status] ?? "default"}>
                    {incident.status}
                  </Badge>
                  <span className="text-xs text-slate-500">
                    {formatRelativeTime(incident.first_seen_at)}
                  </span>
                </div>

                <p className="mt-2 text-sm text-slate-200">
                  {incident.type ?? incident.inc_type ?? "Incident"}{" "}
                  <span className="text-slate-500">#{incident.id.slice(0, 8)}</span>
                </p>

                {incident.queue_ids.length > 0 && (
                  <div className="mt-2 flex flex-wrap gap-1">
                    {incident.queue_ids.map((qid) => (
                      <span
                        key={qid}
                        className="rounded-md bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-400"
                      >
                        {qid.slice(0, 8)}
                      </span>
                    ))}
                  </div>
                )}

                <p className="mt-2 text-[11px] text-slate-500">
                  {formatDateTime(incident.first_seen_at)}
                  {incident.resolved_at && ` → ${formatDateTime(incident.resolved_at)}`}
                </p>

                {incident.findings.length > 0 && (
                  <div className="mt-2 space-y-1">
                    {incident.findings.slice(0, 2).map((f, fi) => (
                      <p key={fi} className="text-xs text-slate-400">
                        • {f.summary}
                      </p>
                    ))}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
