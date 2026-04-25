import { WorkerGraphAPI, Incident } from "./api.js";

export interface IncidentFeedOptions {
  element: HTMLElement;
  baseUrl: string;
  token?: string;
  limit?: number;
  refreshInterval?: number;
}

const SEVERITY_COLORS: Record<string, string> = {
  low: "#22c55e",
  medium: "#eab308",
  high: "#f97316",
  critical: "#ef4444",
};

export class IncidentFeed {
  private el: HTMLElement;
  private api: WorkerGraphAPI;
  private limit: number;
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor(private opts: IncidentFeedOptions) {
    this.el = opts.element;
    this.limit = opts.limit ?? 5;
    this.api = new WorkerGraphAPI({ baseUrl: opts.baseUrl, token: opts.token });
    this.el.innerHTML = `<div style="font-family:system-ui,sans-serif;font-size:13px;color:#888;">Loading…</div>`;
    this.start();
  }

  private render(incidents: Incident[]): void {
    if (!incidents.length) {
      this.el.innerHTML = `<div style="font-family:system-ui,sans-serif;font-size:13px;color:#888;">No incidents</div>`;
      return;
    }
    const items = incidents.map((i) => {
      const color = SEVERITY_COLORS[i.severity] ?? "#6b7280";
      const time = new Date(i.createdAt).toLocaleString();
      return `
        <div style="display:flex;align-items:center;gap:8px;padding:6px 0;border-bottom:1px solid #e5e7eb;">
          <span style="display:inline-block;padding:2px 6px;border-radius:4px;font-size:11px;font-weight:600;color:#fff;background:${color};">${i.severity}</span>
          <span style="flex:1;font-size:13px;color:#111;">${this.escapeHtml(i.title)}</span>
          <span style="font-size:11px;color:#888;white-space:nowrap;">${time}</span>
        </div>`;
    });
    this.el.innerHTML = `<div style="font-family:system-ui,sans-serif;">${items.join("")}</div>`;
  }

  private async refresh(): Promise<void> {
    try {
      const incidents = await this.api.fetchIncidents(this.limit);
      this.render(incidents);
    } catch {
      this.el.innerHTML = `<span style="color:#ef4444;font-size:13px;">⚠ Failed to load incidents</span>`;
    }
  }

  private start(): void {
    this.refresh();
    this.timer = setInterval(() => this.refresh(), this.opts.refreshInterval ?? 60_000);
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
