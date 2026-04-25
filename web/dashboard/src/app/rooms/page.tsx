"use client";

import { useQuery } from "@tanstack/react-query";
import { StatsCard } from "@/components/StatsCard";
import { StatusBadge } from "@/components/StatusBadge";
import { LoadingSkeleton } from "@/components/LoadingSkeleton";
import { ErrorState } from "@/components/ErrorState";

const API = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

interface Room {
  id: string;
  incident_id: string;
  title: string;
  status: string;
  created_by: string;
  created_at: string;
  resolved_at?: string;
  participants: any[];
  annotations: any[];
  checklist: any[];
}

async function fetchRooms(): Promise<Room[]> {
  const res = await fetch(`${API}/v1/rooms`);
  if (!res.ok) return [];
  const json = await res.json();
  return json.data || [];
}

export default function RoomsPage() {
  const { data: rooms, isLoading, error } = useQuery({
    queryKey: ["rooms"],
    queryFn: fetchRooms,
    refetchInterval: 10000,
  });

  if (isLoading) return <LoadingSkeleton />;
  if (error) return <ErrorState message="Failed to load war rooms" />;

  const active = rooms?.filter((r) => r.status === "active").length ?? 0;
  const resolved = rooms?.filter((r) => r.status === "resolved").length ?? 0;

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold text-white">War Rooms</h1>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <StatsCard title="Active" value={active} />
        <StatsCard title="Resolved" value={resolved} />
        <StatsCard title="Total" value={rooms?.length ?? 0} />
      </div>

      <div className="space-y-3">
        {(rooms ?? []).map((room) => (
          <div key={room.id} className="panel p-4">
            <div className="flex items-center justify-between mb-2">
              <h3 className="text-white font-semibold">{room.title}</h3>
              <StatusBadge
                status={room.status === "active" ? "healthy" : room.status === "resolved" ? "stalled" : "unknown"}
                label={room.status}
              />
            </div>
            <div className="grid grid-cols-2 md:grid-cols-4 gap-2 text-sm text-slate-400">
              <span>Incident: {room.incident_id}</span>
              <span>By: {room.created_by}</span>
              <span>Participants: {room.participants?.length ?? 0}</span>
              <span>Annotations: {room.annotations?.length ?? 0}</span>
            </div>
          </div>
        ))}
        {(rooms ?? []).length === 0 && (
          <div className="panel p-8 text-center text-slate-500">
            No war rooms active. Create one via POST /v1/rooms.
          </div>
        )}
      </div>
    </div>
  );
}
