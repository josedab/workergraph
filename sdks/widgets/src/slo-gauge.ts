import { WorkerGraphAPI } from "./api.js";

export interface SLOGaugeOptions {
  element: HTMLElement;
  sloId: string;
  baseUrl: string;
  token?: string;
  size?: number;
  refreshInterval?: number;
}

function budgetColor(pct: number): string {
  if (pct > 50) return "#22c55e";
  if (pct > 20) return "#eab308";
  return "#ef4444";
}

export class SLOGauge {
  private el: HTMLElement;
  private api: WorkerGraphAPI;
  private sloId: string;
  private size: number;
  private timer: ReturnType<typeof setInterval> | null = null;

  constructor(private opts: SLOGaugeOptions) {
    this.el = opts.element;
    this.sloId = opts.sloId;
    this.size = opts.size ?? 120;
    this.api = new WorkerGraphAPI({ baseUrl: opts.baseUrl, token: opts.token });
    this.renderGauge(0, "Loading…");
    this.start();
  }

  private renderGauge(budgetRemaining: number, label: string): void {
    const s = this.size;
    const r = s / 2 - 10;
    const circ = 2 * Math.PI * r;
    const pct = Math.max(0, Math.min(100, budgetRemaining));
    const offset = circ - (pct / 100) * circ;
    const color = budgetColor(pct);

    this.el.innerHTML = `
      <svg width="${s}" height="${s}" viewBox="0 0 ${s} ${s}" style="font-family:system-ui,sans-serif;">
        <circle cx="${s / 2}" cy="${s / 2}" r="${r}" fill="none" stroke="#e5e7eb" stroke-width="8"/>
        <circle cx="${s / 2}" cy="${s / 2}" r="${r}" fill="none" stroke="${color}" stroke-width="8"
          stroke-dasharray="${circ}" stroke-dashoffset="${offset}"
          stroke-linecap="round" transform="rotate(-90 ${s / 2} ${s / 2})"
          style="transition:stroke-dashoffset 0.6s ease,stroke 0.6s ease;"/>
        <text x="${s / 2}" y="${s / 2 - 4}" text-anchor="middle" font-size="20" font-weight="700" fill="${color}">${pct.toFixed(1)}%</text>
        <text x="${s / 2}" y="${s / 2 + 14}" text-anchor="middle" font-size="10" fill="#888">${this.escapeHtml(label)}</text>
      </svg>`;
  }

  private async refresh(): Promise<void> {
    try {
      const slo = await this.api.fetchSLO(this.sloId);
      this.renderGauge(slo.budgetRemaining, slo.name);
    } catch {
      this.renderGauge(0, "Error");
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
