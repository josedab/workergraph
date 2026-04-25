"use client";

import { useQuery } from "@tanstack/react-query";
import { StatsCard } from "@/components/StatsCard";
import { LoadingSkeleton } from "@/components/LoadingSkeleton";
import { ErrorState } from "@/components/ErrorState";
import { SLOBurnRate } from "@/components/SLOBurnRate";

const API = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

interface SLO {
  id: string;
  name: string;
  target: number;
  current: number;
  budget_remaining: number;
  queue_id: string;
  metric: string;
}

async function fetchSLOs(): Promise<SLO[]> {
  const res = await fetch(`${API}/v1/slos`);
  if (!res.ok) return [];
  const json = await res.json();
  return json.data || [];
}

export default function SLOsPage() {
  const { data: slos, isLoading, error } = useQuery({
    queryKey: ["slos"],
    queryFn: fetchSLOs,
    refetchInterval: 15000,
  });

  if (isLoading) return <LoadingSkeleton />;
  if (error) return <ErrorState message="Failed to load SLOs" />;

  const breached = slos?.filter((s) => s.budget_remaining <= 0).length ?? 0;
  const atRisk = slos?.filter((s) => s.budget_remaining > 0 && s.budget_remaining < 20).length ?? 0;

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-white">SLO Dashboard</h1>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatsCard title="Total SLOs" value={slos?.length ?? 0} />
        <StatsCard title="Breached" value={breached} />
        <StatsCard title="At Risk" value={atRisk} />
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {(slos ?? []).map((slo) => (
          <div key={slo.id} className="panel p-4">
            <h3 className="text-white font-semibold mb-2">{slo.name || slo.id}</h3>
            <p className="text-sm text-slate-400 mb-3">
              Target: {slo.target}% · Current: {slo.current}%
            </p>
            <SLOBurnRate
              budgetRemaining={slo.budget_remaining}
              target={slo.target}
              current={slo.current}
              label={slo.metric || "availability"}
            />
          </div>
        ))}
        {(slos ?? []).length === 0 && (
          <div className="panel p-8 text-center text-slate-500 col-span-full">
            No SLOs configured. Create one via POST /v1/slos.
          </div>
        )}
      </div>
    </div>
  );
}
