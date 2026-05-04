"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useSSE, type SSEEvent } from "@/lib/useSSE";

interface IncidentFeedEvent {
  eventId: string;
  entityType: string;
  entityId: string;
  eventType: string;
  occurredAt: string;
  data: Record<string, unknown>;
}

interface LiveIncidentFeedProps {
  maxItems?: number;
  filterEntityType?: string;
  className?: string;
}

export default function LiveIncidentFeed({
  maxItems = 50,
  filterEntityType,
  className = "",
}: LiveIncidentFeedProps) {
  const { events, connected, error, clear } = useSSE({ maxEvents: maxItems });
  const [paused, setPaused] = useState(false);
  const [displayEvents, setDisplayEvents] = useState<SSEEvent[]>([]);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (paused) return;
    const filtered = filterEntityType
      ? events.filter(
          (e) =>
            (e.data as IncidentFeedEvent)?.entityType === filterEntityType
        )
      : events;
    setDisplayEvents(filtered);
  }, [events, paused, filterEntityType]);

  const severityColor = useCallback((data: Record<string, unknown>) => {
    const severity = data?.severity || data?.status;
    switch (severity) {
      case "sev1":
      case "stalled":
        return "text-red-400 bg-red-950/50";
      case "sev2":
      case "degraded":
        return "text-amber-400 bg-amber-950/50";
      case "sev3":
        return "text-yellow-400 bg-yellow-950/50";
      case "healthy":
      case "resolved":
        return "text-emerald-400 bg-emerald-950/50";
      default:
        return "text-slate-400 bg-slate-800/50";
    }
  }, []);

  return (
    <div className={`flex flex-col h-full ${className}`}>
      <div className="flex items-center justify-between px-4 py-2 border-b border-slate-700">
        <div className="flex items-center gap-2">
          <span
            className={`h-2 w-2 rounded-full ${
              connected ? "bg-emerald-400 animate-pulse" : "bg-red-400"
            }`}
          />
          <span className="text-sm font-medium text-slate-300">
            Live Feed
          </span>
          <span className="text-xs text-slate-500">
            {displayEvents.length} events
          </span>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={() => setPaused(!paused)}
            className="text-xs px-2 py-1 rounded bg-slate-700 hover:bg-slate-600 text-slate-300"
          >
            {paused ? "▶ Resume" : "⏸ Pause"}
          </button>
          <button
            onClick={clear}
            className="text-xs px-2 py-1 rounded bg-slate-700 hover:bg-slate-600 text-slate-300"
          >
            Clear
          </button>
        </div>
      </div>

      {error && (
        <div className="px-4 py-2 bg-red-950/30 text-red-400 text-xs">
          {error}
        </div>
      )}

      <div
        ref={containerRef}
        className="flex-1 overflow-y-auto divide-y divide-slate-800"
      >
        {displayEvents.length === 0 ? (
          <div className="flex items-center justify-center h-32 text-slate-500 text-sm">
            {connected ? "Waiting for events…" : "Connecting…"}
          </div>
        ) : (
          displayEvents.map((event, i) => {
            const data = event.data as IncidentFeedEvent;
            return (
              <div
                key={event.id || `${event.receivedAt}-${i}`}
                className="px-4 py-2 hover:bg-slate-800/50 transition-colors"
              >
                <div className="flex items-center justify-between">
                  <span
                    className={`text-xs px-1.5 py-0.5 rounded font-mono ${severityColor(
                      (data?.data || {}) as Record<string, unknown>
                    )}`}
                  >
                    {data?.eventType || event.type}
                  </span>
                  <span className="text-xs text-slate-500">
                    {new Date(event.receivedAt).toLocaleTimeString()}
                  </span>
                </div>
                <div className="mt-1 text-xs text-slate-400 truncate">
                  {data?.entityType}: {data?.entityId}
                </div>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
