"use client";

import { useMemo } from "react";

import { cn } from "@/lib/format";
import type { Queue } from "@/lib/api";

interface TopologyEdge {
  from: string;
  to: string;
}

interface TopologyGraphProps {
  queues: Queue[];
  edges?: TopologyEdge[];
  className?: string;
}

interface NodePosition {
  x: number;
  y: number;
  queue: Queue;
}

function nodeColor(queue: Queue): string {
  if (queue.status === "stalled" || queue.risk_score > 70) return "#f87171";
  if (queue.status === "degraded" || queue.risk_score >= 30) return "#fbbf24";
  return "#34d399";
}

export function TopologyGraph({ queues, edges = [], className }: TopologyGraphProps) {
  const nodes = useMemo<NodePosition[]>(() => {
    if (queues.length === 0) return [];

    const cols = Math.ceil(Math.sqrt(queues.length));
    const padding = 80;
    const spacingX = 160;
    const spacingY = 100;

    return queues.map((queue, i) => ({
      x: padding + (i % cols) * spacingX,
      y: padding + Math.floor(i / cols) * spacingY,
      queue,
    }));
  }, [queues]);

  const nodeMap = useMemo(() => {
    const map = new Map<string, NodePosition>();
    nodes.forEach((n) => map.set(n.queue.id, n));
    return map;
  }, [nodes]);

  if (queues.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-700 p-8 text-center text-sm text-slate-400">
        No queues to visualize.
      </div>
    );
  }

  const cols = Math.ceil(Math.sqrt(queues.length));
  const rows = Math.ceil(queues.length / cols);
  const svgWidth = 160 + cols * 160;
  const svgHeight = 120 + rows * 100;

  return (
    <div className={cn("overflow-x-auto rounded-2xl border border-slate-800 bg-slate-900/60 p-4", className)}>
      <svg
        viewBox={`0 0 ${svgWidth} ${svgHeight}`}
        className="w-full"
        role="img"
        aria-label="Queue topology graph"
      >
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
              stroke="#475569"
              strokeWidth="1.5"
              markerEnd="url(#arrowhead)"
            />
          );
        })}

        {/* Arrow marker */}
        <defs>
          <marker id="arrowhead" markerWidth="8" markerHeight="6" refX="28" refY="3" orient="auto">
            <polygon points="0 0, 8 3, 0 6" fill="#475569" />
          </marker>
        </defs>

        {/* Nodes */}
        {nodes.map((node) => (
          <g key={node.queue.id}>
            <circle
              cx={node.x}
              cy={node.y}
              r="22"
              fill={nodeColor(node.queue)}
              fillOpacity="0.15"
              stroke={nodeColor(node.queue)}
              strokeWidth="2"
            />
            <circle
              cx={node.x}
              cy={node.y}
              r="6"
              fill={nodeColor(node.queue)}
            />
            <text
              x={node.x}
              y={node.y + 36}
              textAnchor="middle"
              fill="#cbd5e1"
              fontSize="10"
              fontWeight="500"
            >
              {node.queue.name.length > 16 ? `${node.queue.name.slice(0, 14)}…` : node.queue.name}
            </text>
            <text
              x={node.x}
              y={node.y + 48}
              textAnchor="middle"
              fill="#64748b"
              fontSize="8"
            >
              {node.queue.status} · {Math.round(node.queue.risk_score)}
            </text>
          </g>
        ))}
      </svg>
    </div>
  );
}
