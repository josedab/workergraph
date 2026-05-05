import { WorkerGraphAPI, type ApiOptions } from "./api.js";

export interface CostSparklineOptions extends ApiOptions {
  el: HTMLElement;
  queueId?: string;
  width?: number;
  height?: number;
  refreshInterval?: number;
}

/**
 * CostSparkline renders a compact sparkline chart showing queue cost trends.
 * Uses inline SVG for zero-dependency rendering at ~1KB gzipped.
 * Supports CSS custom properties for theming.
 */
export class CostSparkline {
  private api: WorkerGraphAPI;
  private el: HTMLElement;
  private timer: ReturnType<typeof setInterval> | null = null;
  private width: number;
  private height: number;
  private queueId?: string;

  constructor(opts: CostSparklineOptions) {
    this.api = new WorkerGraphAPI(opts);
    this.el = opts.el;
    this.width = opts.width ?? 120;
    this.height = opts.height ?? 32;
    this.queueId = opts.queueId;
    this.render();
    const interval = opts.refreshInterval ?? 60_000;
    this.timer = setInterval(() => this.render(), interval);
  }

  private async render(): Promise<void> {
    try {
      const queues = await this.api.fetchQueues();
      // Generate sparkline from queue throughput as cost proxy
      const points = queues.slice(0, 12).map((q) => q.throughput || q.depth);
      this.el.innerHTML = this.buildSparkline(points);
    } catch {
      this.el.innerHTML = `<span style="color:var(--wg-error,#ef4444);font-size:11px">—</span>`;
    }
  }

  private buildSparkline(values: number[]): string {
    if (values.length === 0) return "";

    const max = Math.max(...values, 1);
    const padding = 2;
    const w = this.width - padding * 2;
    const h = this.height - padding * 2;
    const step = w / Math.max(values.length - 1, 1);

    const pts = values
      .map((v, i) => {
        const x = padding + i * step;
        const y = padding + h - (v / max) * h;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");

    return `<svg width="${this.width}" height="${this.height}" xmlns="http://www.w3.org/2000/svg">
      <polyline points="${pts}" fill="none" stroke="var(--wg-primary,#3b82f6)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>
    </svg>`;
  }

  destroy(): void {
    if (this.timer) clearInterval(this.timer);
    this.el.innerHTML = "";
  }
}
