"use client";

import LiveTopology from "@/components/LiveTopology";

export default function TopologyPage() {
  return (
    <div className="h-[calc(100vh-6rem)]">
      <div className="flex items-center justify-between mb-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-100">Topology</h1>
          <p className="text-slate-400 text-sm mt-1">
            Live queue → worker → incident graph with real-time updates
          </p>
        </div>
      </div>
      <LiveTopology />
    </div>
  );
}
