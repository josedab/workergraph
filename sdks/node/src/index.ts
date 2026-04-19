/**
 * WorkerGraph Node.js SDK
 * Idiomatic TypeScript client with retry logic, pagination, and typed models.
 */

export const VERSION = "1.0.0";

export interface Config {
  serverUrl: string;
  apiKey?: string;
  workspaceId?: string;
  timeout?: number;
  maxRetries?: number;
  retryDelay?: number;
}

export interface Queue {
  id: string;
  name: string;
  status: string;
  risk_score: number;
  backlog_depth: number;
  retry_rate: number;
  technology: string;
  environment: string;
}

export interface Incident {
  id: string;
  inc_type: string;
  severity: string;
  status: string;
  queue_ids: string[];
  fingerprint: string;
  cluster_id: string;
}

export interface SLO {
  id: string;
  name: string;
  queue_id: string;
  metric: string;
  target: number;
  window: string;
}

export interface Deployment {
  id: string;
  service: string;
  sha: string;
  environment: string;
  deployed_at: string;
  source: string;
}

export interface PaginatedResponse<T> {
  data: T[];
  meta?: { count: number };
}

export class WorkerGraphError extends Error {
  statusCode: number;
  constructor(message: string, statusCode: number = 0) {
    super(message);
    this.name = "WorkerGraphError";
    this.statusCode = statusCode;
  }
}

export class Client {
  private baseUrl: string;
  private config: Required<Config>;

  constructor(config: Config) {
    if (!config.serverUrl) throw new Error("serverUrl is required");
    this.baseUrl = config.serverUrl.replace(/\/$/, "");
    this.config = {
      serverUrl: config.serverUrl,
      apiKey: config.apiKey || "",
      workspaceId: config.workspaceId || "",
      timeout: config.timeout || 10000,
      maxRetries: config.maxRetries || 3,
      retryDelay: config.retryDelay || 1000,
    };
  }

  async listQueues(params?: { status?: string; limit?: number; offset?: number }): Promise<PaginatedResponse<Queue>> {
    const qs = new URLSearchParams();
    if (params?.status) qs.set("status", params.status);
    if (params?.limit) qs.set("limit", String(params.limit));
    if (params?.offset) qs.set("offset", String(params.offset));
    return this.get(`/v1/queues?${qs}`);
  }

  async getQueue(queueId: string): Promise<{ data: Queue }> {
    return this.get(`/v1/queues/${queueId}`);
  }

  async listIncidents(params?: { status?: string; severity?: string; limit?: number }): Promise<PaginatedResponse<Incident>> {
    const qs = new URLSearchParams();
    if (params?.status) qs.set("status", params.status);
    if (params?.severity) qs.set("severity", params.severity);
    if (params?.limit) qs.set("limit", String(params.limit));
    return this.get(`/v1/incidents?${qs}`);
  }

  async listIncidentClusters(): Promise<PaginatedResponse<any>> {
    return this.get("/v1/incidents/clusters");
  }

  async createDeployment(deployment: { service: string; sha: string; environment?: string }): Promise<{ data: Deployment }> {
    return this.post("/v1/deployments", {
      ...deployment,
      source: "node-sdk",
      workspace_id: this.config.workspaceId,
    });
  }

  async listSLOs(): Promise<PaginatedResponse<SLO>> {
    return this.get("/v1/slos");
  }

  async createSLO(slo: { name: string; queue_id: string; metric: string; target: number; window?: string }): Promise<{ data: SLO }> {
    return this.post("/v1/slos", slo);
  }

  async health(): Promise<any> {
    return this.get("/health");
  }

  private async get<T>(path: string): Promise<T> {
    return this.request("GET", path);
  }

  private async post<T>(path: string, body: any): Promise<T> {
    return this.request("POST", path, body);
  }

  private async request<T>(method: string, path: string, body?: any): Promise<T> {
    const url = this.baseUrl + path;
    let lastError: Error | null = null;

    for (let attempt = 0; attempt < this.config.maxRetries; attempt++) {
      try {
        const headers: Record<string, string> = {
          "Content-Type": "application/json",
          "User-Agent": `workergraph-sdk-node/${VERSION}`,
        };
        if (this.config.apiKey) headers["Authorization"] = `Bearer ${this.config.apiKey}`;
        if (this.config.workspaceId) headers["X-Workspace-ID"] = this.config.workspaceId;

        const controller = new AbortController();
        const timeoutId = setTimeout(() => controller.abort(), this.config.timeout);

        const resp = await fetch(url, {
          method,
          headers,
          body: body ? JSON.stringify(body) : undefined,
          signal: controller.signal,
        });
        clearTimeout(timeoutId);

        if (!resp.ok) {
          if (resp.status < 500) throw new WorkerGraphError(`HTTP ${resp.status}`, resp.status);
          throw new Error(`HTTP ${resp.status}`);
        }
        return (await resp.json()) as T;
      } catch (e) {
        lastError = e instanceof Error ? e : new Error(String(e));
        if (e instanceof WorkerGraphError) throw e;
      }
      if (attempt < this.config.maxRetries - 1) {
        await new Promise((r) => setTimeout(r, this.config.retryDelay * 2 ** attempt));
      }
    }
    throw new WorkerGraphError(`request failed after ${this.config.maxRetries} retries: ${lastError?.message}`);
  }
}
