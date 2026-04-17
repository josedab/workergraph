"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "@/lib/format";

const items = [
  { href: "/", label: "Dashboard", description: "Overview" },
  { href: "/queues", label: "Queues", description: "Backlog + risk" },
  { href: "/workers", label: "Workers", description: "Capacity" },
  { href: "/incidents", label: "Incidents", description: "Active alerts" },
  { href: "/policies", label: "Policies", description: "Guardrails" },
];

export function Sidebar() {
  const pathname = usePathname();

  return (
    <aside role="complementary" aria-label="Main navigation" className="border-b border-slate-800 bg-slate-950/90 backdrop-blur md:fixed md:inset-y-0 md:w-72 md:border-b-0 md:border-r">
      <div className="flex h-full flex-col gap-6 px-4 py-5 md:px-6 md:py-8">
        <div className="flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-2xl border border-cyan-400/30 bg-cyan-500/10 text-sm font-semibold text-cyan-300">
            WG
          </div>
          <div>
            <p className="text-[11px] uppercase tracking-[0.3em] text-cyan-300">WorkerGraph</p>
            <h1 className="text-lg font-semibold text-slate-50">Ops Dashboard</h1>
          </div>
        </div>

        <nav aria-label="Primary navigation" className="grid grid-cols-2 gap-2 md:grid-cols-1">
          {items.map((item) => {
            const active = item.href === "/" ? pathname === item.href : pathname.startsWith(item.href);

            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={active ? "page" : undefined}
                className={cn(
                  "rounded-2xl border px-4 py-3 transition",
                  active
                    ? "border-cyan-400/30 bg-cyan-500/10 text-white shadow-lg shadow-cyan-950/30"
                    : "border-slate-800 bg-slate-900/60 text-slate-300 hover:border-slate-700 hover:bg-slate-900",
                )}
              >
                <div className="text-sm font-semibold">{item.label}</div>
                <div className="text-xs text-slate-400">{item.description}</div>
              </Link>
            );
          })}
        </nav>

        <div className="hidden rounded-2xl border border-slate-800 bg-slate-900/60 p-4 md:block">
          <p className="text-xs font-semibold uppercase tracking-[0.2em] text-slate-500">Live data</p>
          <p className="mt-2 text-sm text-slate-300">Auto-refreshing every 30 seconds from the WorkerGraph REST API.</p>
        </div>
      </div>
    </aside>
  );
}
