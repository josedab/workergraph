export interface ApiOptions {
  baseUrl: string;
  token?: string;
}

export interface QueueHealth {
  id: string;
  name: string;
  status: "healthy" | "degraded" | "critical";
  depth: number;
  throughput: number;
}

export interface Incident {
  id: string;
  title: string;
  severity: "low" | "medium" | "high" | "critical";
  status: "open" | "acknowledged" | "resolved";
  createdAt: string;
}

export interface SLO {
  id: string;
  name: string;
  target: number;
  current: number;
  budgetRemaining: number;
}

export class WorkerGraphAPI {
  private baseUrl: string;
  private headers: Record<string, string>;

  constructor(opts: ApiOptions) {
    this.baseUrl = opts.baseUrl.replace(/\/$/, "");
    this.headers = { "Content-Type": "application/json" };
    if (opts.token) {
      this.headers["Authorization"] = `Bearer ${opts.token}`;
    }
  }

  private async get<T>(path: string): Promise<T> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      method: "GET",
      headers: this.headers,
    });
    if (!res.ok) throw new Error(`API error: ${res.status}`);
    return res.json();
  }

  async fetchQueues(): Promise<QueueHealth[]> {
    return this.get<QueueHealth[]>("/api/v1/queues/health");
  }

  async fetchQueue(id: string): Promise<QueueHealth> {
    return this.get<QueueHealth>(`/api/v1/queues/${encodeURIComponent(id)}/health`);
  }

  async fetchIncidents(limit = 5): Promise<Incident[]> {
    return this.get<Incident[]>(`/api/v1/incidents?limit=${limit}`);
  }

  async fetchSLOs(): Promise<SLO[]> {
    return this.get<SLO[]>("/api/v1/slos");
  }

  async fetchSLO(id: string): Promise<SLO> {
    return this.get<SLO>(`/api/v1/slos/${encodeURIComponent(id)}`);
  }
}
