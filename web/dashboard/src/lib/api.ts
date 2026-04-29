const API_BASE = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

type QueryParamValue = string | number | undefined | null;

type QueryParams = Record<string, QueryParamValue>;

export interface ListMeta {
  count?: number;
  generated_at?: string;
}

export interface Queue {
  id: string;
  workspace_id: string;
  name: string;
  technology: string;
  environment: string;
  status: string;
  risk_score: number;
  backlog_depth: number;
  retry_rate: number;
  drain_eta_seconds: number;
  owner_id: string;
  policy_ids?: string[];
  source_metadata?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface Owner {
  id: string;
  workspace_id: string;
  team_name: string;
  slack_channel: string;
  service_catalog_ref: string;
  runbook_url: string;
}

export interface Worker {
  id: string;
  workspace_id: string;
  pool_id: string;
  technology: string;
  host: string;
  region: string;
  status: string;
  occupancy: number;
  last_heartbeat_at: string;
}

export interface WorkerPool {
  id: string;
  workspace_id: string;
  service: string;
  technology: string;
  environment: string;
  region: string;
  desired_capacity: number;
  actual_capacity: number;
  status: string;
}

export interface Finding {
  summary: string;
  confidence: number;
  evidence_refs: string[];
}

export interface Incident {
  id: string;
  workspace_id: string;
  type?: string;
  inc_type?: string;
  severity: string;
  status: string;
  queue_ids: string[];
  first_seen_at: string;
  resolved_at?: string | null;
  findings: Finding[];
}

export interface Policy {
  id: string;
  workspace_id: string;
  action_type: string;
  scope: string;
  approval_mode: string;
  conditions: Record<string, unknown>;
  max_batch_size: number;
}

export interface Job {
  id: string;
  workspace_id: string;
  queue_id: string;
  job_type: string;
  status: string;
  correlation_id: string;
  payload_classification: string;
  created_at: string;
  updated_at: string;
}

export interface Attempt {
  id: string;
  workspace_id: string;
  job_id: string;
  worker_id: string;
  number: number;
  status: string;
  started_at: string;
  ended_at: string;
  failure_reason: string;
  dependency: string;
}

export interface RemediationPlan {
  id: string;
  workspace_id: string;
  incident_id: string;
  risk_level: string;
  status: string;
  summary: string;
  required_approvals: string[];
  steps: Array<{
    step: number;
    action: string;
    target: string;
    expected_effect: string;
    parameters?: Record<string, unknown>;
  }>;
  rollback: string[];
  evidence: string[];
  created_by: string;
  created_at: string;
}

export interface AuditEntry {
  id: string;
  action: string;
  actor: string;
  target_type: string;
  target_id: string;
  detail?: Record<string, unknown>;
  created_at: string;
}

export interface QueueListResponse {
  data: Queue[];
  meta?: ListMeta;
}

export interface QueueDetailResponse {
  data: Queue;
  owner?: Owner;
  policies?: Policy[];
}

export interface WorkerListResponse {
  workers: Worker[];
  pools: WorkerPool[];
  meta?: ListMeta;
}

export interface IncidentListResponse {
  data: Incident[];
  meta?: ListMeta;
}

export interface IncidentDetailResponse {
  data: Incident;
  remediations?: RemediationPlan[];
  audit?: AuditEntry[];
}

export interface JobDetailResponse {
  job: Job;
  attempts: Attempt[];
  queue?: Queue;
  owner?: Owner;
}

export interface AdapterHealth {
  status?: string;
  message?: string;
  checked_at?: string;
  latency_ms?: number;
  details?: Record<string, unknown>;
}

export interface HealthResponse {
  status: string;
  generated_at?: string;
  adapters?: Record<string, AdapterHealth>;
}

function buildUrl(path: string, params?: QueryParams) {
  const url = new URL(path, API_BASE);

  Object.entries(params ?? {}).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== "") {
      url.searchParams.set(key, String(value));
    }
  });

  return url.toString();
}

async function request<T>(path: string, options?: RequestInit, params?: QueryParams) {
  const response = await fetch(buildUrl(path, params), {
    ...options,
    cache: "no-store",
    headers: {
      ...(options?.body ? { "Content-Type": "application/json" } : {}),
      ...(options?.headers ?? {}),
    },
  });

  const contentType = response.headers.get("content-type") ?? "";
  const payload = contentType.includes("application/json")
    ? ((await response.json()) as unknown)
    : await response.text();

  if (!response.ok) {
    const message =
      typeof payload === "object" && payload && "message" in payload
        ? String((payload as { message?: unknown }).message ?? `API error: ${response.status}`)
        : `API error: ${response.status}`;

    throw new Error(message);
  }

  return payload as T;
}

function normalizeIncident(incident: Incident): Incident {
  return {
    ...incident,
    type: incident.type ?? incident.inc_type ?? "unknown",
    inc_type: incident.inc_type ?? incident.type ?? "unknown",
  };
}

function normalizeListPayload<T>(payload: unknown): { data: T[]; meta?: ListMeta } {
  if (Array.isArray(payload)) {
    return { data: payload as T[] };
  }

  if (payload && typeof payload === "object" && Array.isArray((payload as { data?: unknown }).data)) {
    const listPayload = payload as { data: T[]; meta?: ListMeta };
    return { data: listPayload.data, meta: listPayload.meta };
  }

  return { data: [] };
}

export async function fetchQueues(params?: QueryParams): Promise<QueueListResponse> {
  const payload = await request<unknown>("/v1/queues", undefined, params);
  return normalizeListPayload<Queue>(payload);
}

export async function fetchQueue(id: string): Promise<QueueDetailResponse> {
  const payload = await request<QueueDetailResponse | Queue>(`/v1/queues/${id}`);

  if (payload && typeof payload === "object" && "data" in payload) {
    return payload as QueueDetailResponse;
  }

  return { data: payload as Queue };
}

export async function fetchWorkers(params?: QueryParams): Promise<WorkerListResponse> {
  const payload = await request<unknown>("/v1/workers", undefined, params);

  if (Array.isArray(payload)) {
    return { workers: payload as Worker[], pools: [] };
  }

  if (payload && typeof payload === "object") {
    const data = (payload as { data?: unknown; meta?: ListMeta }).data;

    if (Array.isArray(data)) {
      return { workers: data as Worker[], pools: [], meta: (payload as { meta?: ListMeta }).meta };
    }

    if (data && typeof data === "object") {
      const typedData = data as { workers?: Worker[]; pools?: WorkerPool[] };
      return {
        workers: typedData.workers ?? [],
        pools: typedData.pools ?? [],
        meta: (payload as { meta?: ListMeta }).meta,
      };
    }
  }

  return { workers: [], pools: [] };
}

export async function fetchIncidents(params?: QueryParams): Promise<IncidentListResponse> {
  const payload = await request<unknown>("/v1/incidents", undefined, params);
  const normalized = normalizeListPayload<Incident>(payload);
  return { ...normalized, data: normalized.data.map(normalizeIncident) };
}

export async function fetchIncident(id: string): Promise<IncidentDetailResponse> {
  const payload = await request<IncidentDetailResponse | Incident>(`/v1/incidents/${id}`);

  if (payload && typeof payload === "object" && "data" in payload) {
    const typed = payload as IncidentDetailResponse;
    return { ...typed, data: normalizeIncident(typed.data) };
  }

  return { data: normalizeIncident(payload as Incident) };
}

export async function fetchJob(id: string): Promise<JobDetailResponse> {
  return request<JobDetailResponse>(`/v1/jobs/${id}`);
}

export async function fetchPolicies(): Promise<Policy[]> {
  const payload = await request<unknown>("/v1/policies");
  return normalizeListPayload<Policy>(payload).data;
}

export async function fetchHealth(): Promise<HealthResponse> {
  return request<HealthResponse>("/health");
}

export async function fetchAdaptersHealth(): Promise<Record<string, AdapterHealth>> {
  const payload = await request<unknown>("/v1/adapters/health");

  if (payload && typeof payload === "object" && "data" in payload) {
    return ((payload as { data?: Record<string, AdapterHealth> }).data ?? {}) as Record<
      string,
      AdapterHealth
    >;
  }

  return (payload as Record<string, AdapterHealth>) ?? {};
}

export async function fetchGraphQuery(query: Record<string, unknown>) {
  return request<{ data: unknown }>("/v1/graph/query", {
    method: "POST",
    body: JSON.stringify(query),
  });
}

export interface TraceSpan {
  span_id: string;
  queue_id: string;
  job_id: string;
  status: string;
  started_at: string;
  ended_at?: string;
  duration_ms?: number;
}

export interface Transaction {
  correlation_id: string;
  spans: TraceSpan[];
  status: string;
  started_at: string;
  ended_at?: string;
  total_duration_ms?: number;
}

export async function fetchTraces(limit?: number): Promise<string[]> {
  const params: QueryParams = {};
  if (limit !== undefined) params.limit = limit;
  const payload = await request<unknown>("/v1/traces", undefined, params);

  if (Array.isArray(payload)) return payload as string[];
  if (payload && typeof payload === "object" && "data" in payload) {
    return ((payload as { data?: string[] }).data ?? []) as string[];
  }
  return [];
}

export async function fetchTrace(correlationId: string): Promise<Transaction> {
  const payload = await request<unknown>(`/v1/traces/${correlationId}`);

  if (payload && typeof payload === "object" && "data" in payload) {
    return (payload as { data: Transaction }).data;
  }
  return payload as Transaction;
}

// --- Playbook API ---

export interface PlaybookTrigger {
  incident_type?: string;
  severity?: string[];
  queue_pattern?: string;
}

export interface PlaybookAction {
  type: string;
  target?: string;
  parameters?: Record<string, unknown>;
}

export interface Playbook {
  id: string;
  name: string;
  description?: string;
  enabled: boolean;
  trigger: PlaybookTrigger;
  actions: PlaybookAction[];
  approval_required: boolean;
  created_at?: string;
  updated_at?: string;
}

export async function fetchPlaybooks(): Promise<Playbook[]> {
  const payload = await request<unknown>("/v1/playbooks");
  return normalizeListPayload<Playbook>(payload).data;
}

export async function createPlaybook(playbook: Partial<Playbook>): Promise<Playbook> {
  return request<Playbook>("/v1/playbooks", {
    method: "POST",
    body: JSON.stringify(playbook),
  });
}

export async function deployPlaybook(id: string): Promise<void> {
  await request<unknown>(`/v1/playbooks/${id}/deploy`, { method: "POST" });
}
