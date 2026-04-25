"use client";

import { useQuery } from "@tanstack/react-query";
import { fetchQueues, type Queue } from "@/lib/api";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { LoadingSkeleton } from "@/components/LoadingSkeleton";
import { ErrorState } from "@/components/ErrorState";

const API = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

interface CostData {
  queue_id: string;
  queue_name: string;
  hourly_cost: number;
  daily_cost: number;
  monthly_cost: number;
  worker_count: number;
}

async function fetchCostQueues(): Promise<CostData[]> {
  const res = await fetch(`${API}/v1/cost/queues`);
  if (!res.ok) return [];
  const json = await res.json();
  return json.data || [];
}

async function fetchCostAnomalies(): Promise<any[]> {
  const res = await fetch(`${API}/v1/cost/anomalies`);
  if (!res.ok) return [];
  const json = await res.json();
  return json.data || [];
}

export default function CostPage() {
  const { data: costs, isLoading, error } = useQuery({
    queryKey: ["cost-queues"],
    queryFn: fetchCostQueues,
    refetchInterval: 30000,
  });

  const { data: anomalies } = useQuery({
    queryKey: ["cost-anomalies"],
    queryFn: fetchCostAnomalies,
    refetchInterval: 60000,
  });

  if (isLoading) return <LoadingSkeleton />;
  if (error) return <ErrorState message="Failed to load cost data" />;

  const totalDaily = costs?.reduce((sum, c) => sum + c.daily_cost, 0) ?? 0;
  const totalMonthly = costs?.reduce((sum, c) => sum + c.monthly_cost, 0) ?? 0;

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-white">Cost Dashboard</h1>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatsCard title="Daily Spend" value={`$${totalDaily.toFixed(2)}`} />
        <StatsCard title="Monthly Estimate" value={`$${totalMonthly.toFixed(2)}`} />
        <StatsCard title="Cost Anomalies" value={anomalies?.length ?? 0} />
      </div>

      <div className="panel p-4">
        <h2 className="text-lg font-semibold text-white mb-4">Cost by Queue</h2>
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left text-slate-300">
            <thead className="text-xs uppercase text-slate-500 border-b border-slate-700">
              <tr>
                <th className="px-4 py-3">Queue</th>
                <th className="px-4 py-3">Workers</th>
                <th className="px-4 py-3">Hourly</th>
                <th className="px-4 py-3">Daily</th>
                <th className="px-4 py-3">Monthly</th>
              </tr>
            </thead>
            <tbody>
              {(costs ?? []).map((c) => (
                <tr key={c.queue_id} className="border-b border-slate-800 hover:bg-slate-800/50">
                  <td className="px-4 py-3 font-medium text-white">{c.queue_name || c.queue_id}</td>
                  <td className="px-4 py-3">{c.worker_count}</td>
                  <td className="px-4 py-3">${c.hourly_cost.toFixed(2)}</td>
                  <td className="px-4 py-3">${c.daily_cost.toFixed(2)}</td>
                  <td className="px-4 py-3">${c.monthly_cost.toFixed(2)}</td>
                </tr>
              ))}
              {(costs ?? []).length === 0 && (
                <tr><td colSpan={5} className="px-4 py-8 text-center text-slate-500">No cost data available</td></tr>
              )}
            </tbody>
          </table>
        </div>
      </div>

      {anomalies && anomalies.length > 0 && (
        <div className="panel p-4">
          <h2 className="text-lg font-semibold text-white mb-4">Cost Anomalies</h2>
          <div className="space-y-2">
            {anomalies.map((a: any, i: number) => (
              <div key={i} className="flex items-center justify-between p-3 rounded bg-slate-800/50">
                <span className="text-slate-300">{a.description || a.queue_id}</span>
                <StatusBadge status="degraded" label={a.severity || "warning"} />
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
