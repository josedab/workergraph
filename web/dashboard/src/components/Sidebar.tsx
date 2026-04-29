"use client";

import { useState, useEffect } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { cn } from "@/lib/format";

const items = [
  { href: "/", label: "Dashboard", description: "Overview" },
  { href: "/queues", label: "Queues", description: "Backlog + risk" },
  { href: "/workers", label: "Workers", description: "Capacity" },
  { href: "/topology", label: "Topology", description: "Live graph view" },
  { href: "/incidents", label: "Incidents", description: "Active alerts" },
  { href: "/traces", label: "Traces", description: "Transaction tracing" },
  { href: "/slos", label: "SLOs", description: "Burn-rate tracking" },
  { href: "/cost", label: "Cost", description: "FinOps dashboard" },
  { href: "/rooms", label: "War Rooms", description: "Incident response" },
  { href: "/playbooks", label: "Playbooks", description: "Automation builder" },
  { href: "/policies", label: "Policies", description: "Guardrails" },
];

export function Sidebar() {
  const pathname = usePathname();
  const [dark, setDark] = useState(true);

  useEffect(() => {
    const root = document.documentElement;
    if (dark) {
      root.classList.add("dark");
    } else {
      root.classList.remove("dark");
    }
  }, [dark]);

  return (
    <aside role="complementary" aria-label="Main navigation" className="border-b border-slate-800 bg-slate-950/90 backdrop-blur md:fixed md:inset-y-0 md:w-72 md:border-b-0 md:border-r">
      <div className="flex h-full flex-col gap-6 px-4 py-5 md:px-6 md:py-8">
        <div className="flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-2xl border border-cyan-400/30 bg-cyan-500/10 text-sm font-semibold text-cyan-300">
            WG
          </div>
          <div className="flex-1">
            <p className="text-[11px] uppercase tracking-[0.3em] text-cyan-300">WorkerGraph</p>
            <h1 className="text-lg font-semibold text-slate-50">Ops Dashboard</h1>
          </div>
          <button
            onClick={() => setDark((v) => !v)}
            className="flex h-8 w-8 items-center justify-center rounded-lg border border-slate-700 bg-slate-800 text-slate-400 transition hover:border-slate-600 hover:bg-slate-700 hover:text-slate-200"
            aria-label={dark ? "Switch to light mode" : "Switch to dark mode"}
            title={dark ? "Switch to light mode" : "Switch to dark mode"}
          >
            {dark ? (
              <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" className="h-4 w-4">
                <path fillRule="evenodd" d="M7.455 2.004a.75.75 0 0 1 .26.77 7 7 0 0 0 9.958 7.967.75.75 0 0 1 1.067.853A8.5 8.5 0 1 1 6.647 1.921a.75.75 0 0 1 .808.083Z" clipRule="evenodd" />
              </svg>
            ) : (
              <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" fill="currentColor" className="h-4 w-4">
                <path d="M10 2a.75.75 0 0 1 .75.75v1.5a.75.75 0 0 1-1.5 0v-1.5A.75.75 0 0 1 10 2ZM10 15a.75.75 0 0 1 .75.75v1.5a.75.75 0 0 1-1.5 0v-1.5A.75.75 0 0 1 10 15ZM10 7a3 3 0 1 0 0 6 3 3 0 0 0 0-6ZM15.657 5.404a.75.75 0 1 0-1.06-1.06l-1.061 1.06a.75.75 0 0 0 1.06 1.06l1.061-1.06ZM6.464 14.596a.75.75 0 1 0-1.06-1.06l-1.06 1.06a.75.75 0 0 0 1.06 1.06l1.06-1.06ZM18 10a.75.75 0 0 1-.75.75h-1.5a.75.75 0 0 1 0-1.5h1.5A.75.75 0 0 1 18 10ZM5 10a.75.75 0 0 1-.75.75h-1.5a.75.75 0 0 1 0-1.5h1.5A.75.75 0 0 1 5 10ZM14.596 15.657a.75.75 0 0 0 1.06-1.06l-1.06-1.061a.75.75 0 1 0-1.06 1.06l1.06 1.061ZM5.404 6.464a.75.75 0 0 0 1.06-1.06l-1.06-1.06a.75.75 0 1 0-1.06 1.06l1.06 1.06Z" />
              </svg>
            )}
          </button>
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
