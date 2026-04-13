import { cn } from "@/lib/format";

type StatsCardProps = {
  label: string;
  value: string | number;
  hint?: string;
  tone?: "default" | "success" | "warning" | "danger" | "info";
};

const toneStyles: Record<NonNullable<StatsCardProps["tone"]>, string> = {
  default: "from-slate-800/80 to-slate-900/80",
  success: "from-emerald-500/10 to-slate-900/80",
  warning: "from-amber-500/10 to-slate-900/80",
  danger: "from-rose-500/10 to-slate-900/80",
  info: "from-cyan-500/10 to-slate-900/80",
};

export function StatsCard({ label, value, hint, tone = "default" }: StatsCardProps) {
  return (
    <div className={cn("panel bg-gradient-to-br p-5", toneStyles[tone])}>
      <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-400">{label}</p>
      <div className="mt-4 text-3xl font-semibold text-white">{value}</div>
      {hint ? <p className="mt-2 text-sm text-slate-400">{hint}</p> : null}
    </div>
  );
}
