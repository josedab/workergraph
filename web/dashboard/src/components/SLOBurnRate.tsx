"use client";

import { cn } from "@/lib/format";

interface SLOBurnRateProps {
  /** Budget remaining as a value between 0 and 1. */
  budgetRemaining: number;
  /** SLO target label, e.g. "99.9%". */
  target?: string;
  /** Name of the SLO. */
  label?: string;
  className?: string;
}

function budgetColor(remaining: number): { bar: string; text: string; bg: string } {
  if (remaining > 0.5) {
    return { bar: "#34d399", text: "text-emerald-300", bg: "bg-emerald-400/10" };
  }
  if (remaining > 0.2) {
    return { bar: "#fbbf24", text: "text-amber-300", bg: "bg-amber-400/10" };
  }
  return { bar: "#f87171", text: "text-rose-300", bg: "bg-rose-400/10" };
}

export function SLOBurnRate({ budgetRemaining, target, label, className }: SLOBurnRateProps) {
  const clamped = Math.max(0, Math.min(1, budgetRemaining));
  const pct = Math.round(clamped * 100);
  const color = budgetColor(clamped);

  return (
    <div className={cn("rounded-2xl border border-slate-800 bg-slate-900/60 p-5", className)}>
      {(label || target) && (
        <div className="mb-3 flex items-center justify-between">
          {label && <p className="text-sm font-semibold text-white">{label}</p>}
          {target && <span className="text-xs text-slate-500">Target: {target}</span>}
        </div>
      )}

      {/* SVG progress bar */}
      <svg
        viewBox="0 0 200 24"
        className="w-full"
        role="img"
        aria-label={`SLO budget remaining: ${pct}%`}
      >
        {/* Background track */}
        <rect x="0" y="4" width="200" height="16" rx="8" fill="#1e293b" />
        {/* Budget bar */}
        {clamped > 0 && (
          <rect
            x="0"
            y="4"
            width={clamped * 200}
            height="16"
            rx="8"
            fill={color.bar}
            opacity="0.85"
          >
            <animate
              attributeName="width"
              from="0"
              to={clamped * 200}
              dur="0.6s"
              fill="freeze"
            />
          </rect>
        )}
        {/* Threshold markers */}
        <line x1="100" y1="2" x2="100" y2="22" stroke="#475569" strokeWidth="1" strokeDasharray="2,2" />
        <line x1="40" y1="2" x2="40" y2="22" stroke="#475569" strokeWidth="1" strokeDasharray="2,2" />
      </svg>

      <div className="mt-2 flex items-center justify-between">
        <span className={cn("text-lg font-semibold", color.text)}>{pct}%</span>
        <span className="text-xs text-slate-500">budget remaining</span>
      </div>
    </div>
  );
}
