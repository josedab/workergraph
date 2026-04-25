import { WorkerGraphAPI, QueueHealth } from "./api.js";

export interface QueueHealthBadgeOptions {
  element: HTMLElement;
  queueId: string;
  baseUrl: string;
  token?: string;
  refreshInterval?: number;
}

const STATUS_COLORS: Record<string, string> = {
  healthy: "#22c55e",
  degraded: "#eab308",
  critical: "#ef4444",
};

export class QueueHealthBadge {
  private el: HTMLElement;
  private api: WorkerGraphAPI;
  private queueId: string;
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor(private opts: QueueHealthBadgeOptions) {
    this.el = opts.element;
    this.queueId = opts.queueId;
    this.api = new WorkerGraphAPI({ baseUrl: opts.baseUrl, token: opts.token });
    this.render({ id: this.queueId, name: "Loading…", status: "healthy", depth: 0, throughput: 0 });
    this.start();
  }

  private render(q: QueueHealth): void {
    const color = STATUS_COLORS[q.status] ?? "#6b7280";
    this.el.innerHTML = `
      <span style="display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:9999px;font-family:system-ui,sans-serif;font-size:13px;background:${color}1a;border:1px solid ${color}44;">
        <span style="width:8px;height:8px;border-radius:50%;background:${color};display:inline-block;"></span>
        <span style="font-weight:600;color:${color};">${this.escapeHtml(q.name)}</span>
        <span style="color:#888;font-size:11px;">depth ${q.depth}</span>
      </span>`;
  }

  private async refresh(): Promise<void> {
    try {
      const q = await this.api.fetchQueue(this.queueId);
      this.render(q);
    } catch {
      this.el.innerHTML = `<span style="color:#ef4444;font-size:13px;">⚠ error</span>`;
    }
  }

  private start(): void {
    this.refresh();
    this.timer = setInterval(() => this.refresh(), this.opts.refreshInterval ?? 30_000);
  }

  destroy(): void {
    if (this.timer) clearInterval(this.timer);
    this.el.innerHTML = "";
  }

  private escapeHtml(s: string): string {
    const d = document.createElement("div");
    d.textContent = s;
    return d.innerHTML;
  }
}
