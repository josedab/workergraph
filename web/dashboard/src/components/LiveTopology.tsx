"use client";

import { useState, useMemo, useCallback, useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { fetchQueues, fetchWorkers, fetchIncidents, fetchGraphQuery, type Queue, type Worker, type Incident } from "@/lib/api";
import StatusBadge from "@/components/StatusBadge";

interface GraphNode {
  id: string;
  type: "queue" | "worker" | "incident" | "pool";
  label: string;
  status: string;
  x: number;
  y: number;
  vx: number;
  vy: number;
  risk?: number;
  meta?: Record<string, unknown>;
}

interface GraphEdge {
  from: string;
  to: string;
  type: string;
}

function healthColor(status: string, risk?: number): string {
  if (status === "stalled" || (risk && risk > 70)) return "#ef4444";
  if (status === "degraded" || (risk && risk >= 30)) return "#f59e0b";
  if (status === "offline") return "#6b7280";
  return "#22c55e";
}

function nodeRadius(type: string): number {
  switch (type) {
    case "queue": return 24;
    case "worker": return 16;
    case "incident": return 20;
    case "pool": return 18;
    default: return 14;
  }
}

function nodeIcon(type: string): string {
  switch (type) {
    case "queue": return "Q";
    case "worker": return "W";
    case "incident": return "!";
    case "pool": return "P";
    default: return "·";
  }
}

export default function LiveTopology() {
  const canvasRef = useRef<HTMLDivElement>(null);
  const [selectedNode, setSelectedNode] = useState<GraphNode | null>(null);
  const [dimensions, setDimensions] = useState({ width: 800, height: 500 });

  const { data: queues = [] } = useQuery({
    queryKey: ["queues-topo"],
    queryFn: () => fetchQueues().then(r => r.data),
    refetchInterval: 10000,
  });

  const { data: workersData } = useQuery({
    queryKey: ["workers-topo"],
    queryFn: fetchWorkers,
    refetchInterval: 10000,
  });

  const { data: incidents = [] } = useQuery({
    queryKey: ["incidents-topo"],
    queryFn: () => fetchIncidents({ status: "active" }).then(r => r.data),
    refetchInterval: 10000,
  });

  const workers = workersData?.workers ?? [];

  // Build force-directed graph
  const { nodes, edges } = useMemo(() => {
    const graphNodes: GraphNode[] = [];
    const graphEdges: GraphEdge[] = [];
    const centerX = dimensions.width / 2;
    const centerY = dimensions.height / 2;

    // Add queue nodes in a circle
    queues.forEach((q: Queue, i: number) => {
      const angle = (2 * Math.PI * i) / Math.max(queues.length, 1);
      const radius = Math.min(dimensions.width, dimensions.height) * 0.3;
      graphNodes.push({
        id: q.id,
        type: "queue",
        label: q.name || q.id.split(":").pop() || q.id,
        status: q.status,
        risk: q.risk_score,
        x: centerX + Math.cos(angle) * radius + (Math.random() - 0.5) * 20,
        y: centerY + Math.sin(angle) * radius + (Math.random() - 0.5) * 20,
        vx: 0,
        vy: 0,
        meta: { technology: q.technology, backlog: q.backlog_depth, retry_rate: q.retry_rate },
      });
    });

    // Add worker nodes
    workers.forEach((w: Worker, i: number) => {
      const angle = (2 * Math.PI * i) / Math.max(workers.length, 1) + 0.5;
      const radius = Math.min(dimensions.width, dimensions.height) * 0.15;
      graphNodes.push({
        id: w.id,
        type: "worker",
        label: w.host || w.id.split(":").pop() || w.id,
        status: w.status,
        x: centerX + Math.cos(angle) * radius + (Math.random() - 0.5) * 30,
        y: centerY + Math.sin(angle) * radius + (Math.random() - 0.5) * 30,
        vx: 0,
        vy: 0,
        meta: { pool_id: w.pool_id, occupancy: w.occupancy },
      });
    });

    // Add incident nodes
    incidents.forEach((inc: Incident, i: number) => {
      const angle = (2 * Math.PI * i) / Math.max(incidents.length, 1) + 1;
      const radius = Math.min(dimensions.width, dimensions.height) * 0.38;
      graphNodes.push({
        id: inc.id,
        type: "incident",
        label: (inc.type || inc.inc_type || "incident").replace(/_/g, " "),
        status: inc.severity,
        x: centerX + Math.cos(angle) * radius,
        y: centerY + Math.sin(angle) * radius,
        vx: 0,
        vy: 0,
        meta: { severity: inc.severity, queue_ids: inc.queue_ids },
      });

      // Connect incidents to affected queues
      (inc.queue_ids || []).forEach((qid: string) => {
        graphEdges.push({ from: inc.id, to: qid, type: "affects" });
      });
    });

    return { nodes: graphNodes, edges: graphEdges };
  }, [queues, workers, incidents, dimensions]);

  // Observe container size
  useEffect(() => {
    const el = canvasRef.current;
    if (!el) return;
    const obs = new ResizeObserver((entries) => {
      const { width, height } = entries[0].contentRect;
      if (width > 0 && height > 0) {
        setDimensions({ width, height: Math.max(height, 400) });
      }
    });
    obs.observe(el);
    return () => obs.disconnect();
  }, []);

  // SSE for real-time updates
  useEffect(() => {
    const apiBase = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";
    let es: EventSource | null = null;
    try {
      es = new EventSource(`${apiBase}/v1/stream`);
      es.onerror = () => es?.close();
    } catch {
      // SSE not available
    }
    return () => es?.close();
  }, []);

  const nodeMap = useMemo(() => {
    const map = new Map<string, GraphNode>();
    nodes.forEach((n) => map.set(n.id, n));
    return map;
  }, [nodes]);

  const handleNodeClick = useCallback((node: GraphNode) => {
    setSelectedNode(selectedNode?.id === node.id ? null : node);
  }, [selectedNode]);

  return (
    <div className="flex gap-4 h-full">
      {/* Graph Canvas */}
      <div ref={canvasRef} className="flex-1 rounded-2xl border border-slate-800 bg-slate-900/60 overflow-hidden relative">
        <div className="absolute top-3 left-3 flex gap-2 z-10">
          <span className="flex items-center gap-1 text-xs text-slate-400">
            <span className="w-2 h-2 rounded-full bg-green-500" /> Healthy
          </span>
          <span className="flex items-center gap-1 text-xs text-slate-400">
            <span className="w-2 h-2 rounded-full bg-amber-500" /> Degraded
          </span>
          <span className="flex items-center gap-1 text-xs text-slate-400">
            <span className="w-2 h-2 rounded-full bg-red-500" /> Critical
          </span>
        </div>

        <svg
          viewBox={`0 0 ${dimensions.width} ${dimensions.height}`}
          className="w-full h-full min-h-[400px]"
          role="img"
          aria-label="Live topology graph"
        >
          <defs>
            <marker id="arrow-topo" markerWidth="8" markerHeight="6" refX="24" refY="3" orient="auto">
              <polygon points="0 0, 8 3, 0 6" fill="#475569" />
            </marker>
            <filter id="glow">
              <feGaussianBlur stdDeviation="3" result="blur" />
              <feMerge>
                <feMergeNode in="blur" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>

          {/* Edges */}
          {edges.map((edge, i) => {
            const from = nodeMap.get(edge.from);
            const to = nodeMap.get(edge.to);
            if (!from || !to) return null;
            return (
              <line
                key={`edge-${i}`}
                x1={from.x}
                y1={from.y}
                x2={to.x}
                y2={to.y}
                stroke={edge.type === "affects" ? "#ef444460" : "#47556940"}
                strokeWidth={edge.type === "affects" ? 2 : 1}
                strokeDasharray={edge.type === "affects" ? "4,4" : undefined}
                markerEnd="url(#arrow-topo)"
              />
            );
          })}

          {/* Nodes */}
          {nodes.map((node) => {
            const color = healthColor(node.status, node.risk);
            const r = nodeRadius(node.type);
            const isSelected = selectedNode?.id === node.id;

            return (
              <g
                key={node.id}
                onClick={() => handleNodeClick(node)}
                className="cursor-pointer"
                role="button"
                tabIndex={0}
              >
                {/* Pulse animation for incidents */}
                {node.type === "incident" && (
                  <circle cx={node.x} cy={node.y} r={r + 8} fill={color} opacity={0.15}>
                    <animate attributeName="r" values={`${r + 4};${r + 12};${r + 4}`} dur="2s" repeatCount="indefinite" />
                    <animate attributeName="opacity" values="0.2;0.05;0.2" dur="2s" repeatCount="indefinite" />
                  </circle>
                )}

                {/* Selection ring */}
                {isSelected && (
                  <circle cx={node.x} cy={node.y} r={r + 4} fill="none" stroke="#06b6d4" strokeWidth="2" />
                )}

                {/* Node circle */}
                <circle
                  cx={node.x}
                  cy={node.y}
                  r={r}
                  fill={`${color}20`}
                  stroke={color}
                  strokeWidth={isSelected ? 3 : 2}
                  filter={node.type === "incident" ? "url(#glow)" : undefined}
                />

                {/* Icon */}
                <text
                  x={node.x}
                  y={node.y + 4}
                  textAnchor="middle"
                  fill={color}
                  fontSize={node.type === "incident" ? 14 : 10}
                  fontWeight="bold"
                >
                  {nodeIcon(node.type)}
                </text>

                {/* Label */}
                <text
                  x={node.x}
                  y={node.y + r + 14}
                  textAnchor="middle"
                  fill="#94a3b8"
                  fontSize="9"
                  fontWeight="500"
                >
                  {node.label.length > 18 ? `${node.label.slice(0, 16)}…` : node.label}
                </text>
              </g>
            );
          })}
        </svg>

        {/* Stats */}
        <div className="absolute bottom-3 left-3 text-xs text-slate-500">
          {nodes.length} nodes · {edges.length} edges
        </div>
      </div>

      {/* Side Panel */}
      {selectedNode && (
        <div className="w-80 bg-slate-800/80 rounded-2xl border border-slate-700 p-5 overflow-y-auto">
          <div className="flex items-center justify-between mb-4">
            <h3 className="text-sm font-semibold text-slate-200 uppercase tracking-wide">
              {selectedNode.type} Details
            </h3>
            <button
              onClick={() => setSelectedNode(null)}
              className="text-slate-400 hover:text-slate-200 text-sm"
            >
              ✕
            </button>
          </div>

          <div className="space-y-3">
            <div>
              <span className="text-xs text-slate-500">Name</span>
              <p className="text-sm text-slate-200 font-medium">{selectedNode.label}</p>
            </div>
            <div>
              <span className="text-xs text-slate-500">ID</span>
              <p className="text-xs text-slate-400 font-mono break-all">{selectedNode.id}</p>
            </div>
            <div className="flex gap-3">
              <div>
                <span className="text-xs text-slate-500">Status</span>
                <div className="mt-1">
                  <StatusBadge status={selectedNode.status} />
                </div>
              </div>
              {selectedNode.risk !== undefined && (
                <div>
                  <span className="text-xs text-slate-500">Risk Score</span>
                  <p className="text-sm text-slate-200 font-semibold mt-1">
                    {Math.round(selectedNode.risk)}
                  </p>
                </div>
              )}
            </div>

            {selectedNode.meta && (
              <div>
                <span className="text-xs text-slate-500">Attributes</span>
                <div className="mt-1 space-y-1">
                  {Object.entries(selectedNode.meta).map(([key, value]) => (
                    <div key={key} className="flex justify-between text-xs">
                      <span className="text-slate-500">{key}</span>
                      <span className="text-slate-300">
                        {typeof value === "object" ? JSON.stringify(value) : String(value)}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Connected edges */}
            <div>
              <span className="text-xs text-slate-500">Connections</span>
              <div className="mt-1 space-y-1">
                {edges
                  .filter((e) => e.from === selectedNode.id || e.to === selectedNode.id)
                  .map((e, i) => {
                    const otherId = e.from === selectedNode.id ? e.to : e.from;
                    const otherNode = nodeMap.get(otherId);
                    return (
                      <div
                        key={i}
                        className="text-xs text-slate-400 cursor-pointer hover:text-cyan-400"
                        onClick={() => {
                          if (otherNode) setSelectedNode(otherNode);
                        }}
                      >
                        {e.type} → {otherNode?.label ?? otherId}
                      </div>
                    );
                  })}
                {edges.filter((e) => e.from === selectedNode.id || e.to === selectedNode.id).length === 0 && (
                  <span className="text-xs text-slate-500 italic">No connections</span>
                )}
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
