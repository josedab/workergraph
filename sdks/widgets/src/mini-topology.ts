import { WorkerGraphAPI, type ApiOptions } from "./api.js";

export interface MiniTopologyOptions extends ApiOptions {
  el: HTMLElement;
  width?: number;
  height?: number;
  refreshInterval?: number;
}

interface TopoNode {
  id: string;
  name: string;
  status: string;
  x: number;
  y: number;
}

/**
 * MiniTopology renders a compact queue dependency topology visualization.
 * Shows queue nodes as circles with status-colored borders and simple
 * connection lines representing data flow between queues.
 */
export class MiniTopology {
  private api: WorkerGraphAPI;
  private el: HTMLElement;
  private timer: ReturnType<typeof setInterval> | null = null;
  private width: number;
  private height: number;

  constructor(opts: MiniTopologyOptions) {
    this.api = new WorkerGraphAPI(opts);
    this.el = opts.el;
    this.width = opts.width ?? 300;
    this.height = opts.height ?? 200;
    this.render();
    const interval = opts.refreshInterval ?? 30_000;
    this.timer = setInterval(() => this.render(), interval);
  }

  private async render(): Promise<void> {
    try {
      const queues = await this.api.fetchQueues();
      const nodes: TopoNode[] = queues.map((q, i) => ({
        id: q.id,
        name: q.name,
        status: q.status,
        x: 30 + (i % 4) * 70,
        y: 30 + Math.floor(i / 4) * 60,
      }));
      this.el.innerHTML = this.buildSVG(nodes);
    } catch {
      this.el.innerHTML = `<span style="color:var(--wg-error,#ef4444);font-size:12px">Failed to load topology</span>`;
    }
  }

  private buildSVG(nodes: TopoNode[]): string {
    const statusColor = (s: string) => {
      switch (s) {
        case "healthy": return "var(--wg-success, #22c55e)";
        case "degraded": return "var(--wg-warning, #f59e0b)";
        case "critical": return "var(--wg-error, #ef4444)";
        default: return "var(--wg-muted, #94a3b8)";
      }
    };

    let svg = `<svg width="${this.width}" height="${this.height}" xmlns="http://www.w3.org/2000/svg" style="font-family:var(--wg-font,system-ui)">`;

    // Draw edges (simple sequential connections)
    for (let i = 0; i < nodes.length - 1; i++) {
      svg += `<line x1="${nodes[i].x}" y1="${nodes[i].y}" x2="${nodes[i + 1].x}" y2="${nodes[i + 1].y}" stroke="var(--wg-border,#e2e8f0)" stroke-width="1"/>`;
    }

    // Draw nodes
    for (const n of nodes) {
      svg += `<circle cx="${n.x}" cy="${n.y}" r="12" fill="var(--wg-bg,#fff)" stroke="${statusColor(n.status)}" stroke-width="2"/>`;
      svg += `<text x="${n.x}" y="${n.y + 24}" text-anchor="middle" font-size="9" fill="var(--wg-text,#334155)">${n.name.slice(0, 8)}</text>`;
    }

    svg += "</svg>";
    return svg;
  }

  destroy(): void {
    if (this.timer) clearInterval(this.timer);
    this.el.innerHTML = "";
  }
}
