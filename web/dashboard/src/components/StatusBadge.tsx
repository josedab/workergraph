import { cn } from "@/lib/format";

type StatusBadgeProps = {
  value?: string | null;
  variant?: "status" | "severity" | "neutral";
  className?: string;
};

const statusStyles: Record<string, string> = {
  healthy: "border-emerald-400/30 bg-emerald-400/10 text-emerald-300",
  active: "border-rose-400/30 bg-rose-400/10 text-rose-300",
  degraded: "border-amber-400/30 bg-amber-400/10 text-amber-300",
  stalled: "border-rose-500/30 bg-rose-500/10 text-rose-200",
  busy: "border-amber-400/30 bg-amber-400/10 text-amber-300",
  idle: "border-emerald-400/30 bg-emerald-400/10 text-emerald-300",
  offline: "border-rose-400/30 bg-rose-400/10 text-rose-300",
  resolved: "border-emerald-400/30 bg-emerald-400/10 text-emerald-300",
  pending: "border-slate-500/30 bg-slate-500/10 text-slate-300",
  approval_required: "border-violet-400/30 bg-violet-400/10 text-violet-300",
  approved: "border-sky-400/30 bg-sky-400/10 text-sky-300",
};

const severityStyles: Record<string, string> = {
  sev1: "border-rose-500/30 bg-rose-500/10 text-rose-200",
  sev2: "border-orange-400/30 bg-orange-400/10 text-orange-200",
  sev3: "border-amber-400/30 bg-amber-400/10 text-amber-200",
  sev4: "border-sky-400/30 bg-sky-400/10 text-sky-200",
  sev5: "border-slate-500/30 bg-slate-500/10 text-slate-300",
};

export function StatusBadge({ value, variant = "status", className }: StatusBadgeProps) {
  const normalized = value?.toLowerCase() ?? "unknown";
  const label = normalized.replace(/[_-]/g, " ");
  const palette = variant === "severity" ? severityStyles : statusStyles;

  return (
    <span
      role="status"
      aria-label={`Status: ${label}`}
      className={cn(
        "inline-flex items-center rounded-full border px-2.5 py-1 text-xs font-semibold capitalize tracking-wide",
        palette[normalized] ?? "border-slate-700 bg-slate-800 text-slate-300",
        className,
      )}
    >
      {label}
    </span>
  );
}
