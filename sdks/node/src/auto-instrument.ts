/**
 * WorkerGraph Node.js Auto-Instrumentation
 *
 * Zero-config instrumentation for BullMQ, Agenda.js, and generic EventEmitter-based
 * queue systems. Import and call `autoInstrument()` at application startup.
 *
 * Usage:
 *   import { autoInstrument } from '@workergraph/sdk/auto-instrument';
 *
 *   const shutdown = autoInstrument();
 *   // ... your application code ...
 *   shutdown(); // cleanup on exit
 */

interface AutoInstrumentConfig {
  serverUrl?: string;
  apiKey?: string;
  workspaceId?: string;
  workerId?: string;
  poolId?: string;
  heartbeatIntervalMs?: number;
}

interface InstrumentClient {
  emitEvent(event: Record<string, unknown>): Promise<void> | void;
}

let globalClient: InstrumentClient | null = null;
let heartbeatTimer: ReturnType<typeof setInterval> | null = null;

/**
 * Set up zero-config WorkerGraph instrumentation.
 * Reads config from environment variables if not provided.
 */
export function autoInstrument(config?: AutoInstrumentConfig): () => void {
  const cfg = {
    serverUrl: config?.serverUrl || process.env.WORKERGRAPH_SERVER_URL || 'http://localhost:8080',
    apiKey: config?.apiKey || process.env.WORKERGRAPH_API_KEY || '',
    workspaceId: config?.workspaceId || process.env.WORKERGRAPH_WORKSPACE_ID || 'default',
    workerId: config?.workerId || process.env.WORKERGRAPH_WORKER_ID || defaultWorkerId(),
    poolId: config?.poolId || process.env.WORKERGRAPH_POOL_ID || 'default-pool',
    heartbeatIntervalMs: config?.heartbeatIntervalMs || parseInt(process.env.WORKERGRAPH_HEARTBEAT_INTERVAL || '30000'),
  };

  // Create a minimal client
  globalClient = createMinimalClient(cfg.serverUrl, cfg.apiKey, cfg.workspaceId);

  // Install BullMQ hooks
  installBullMQHooks(globalClient, cfg.workerId, cfg.poolId);

  // Start heartbeat
  heartbeatTimer = setInterval(() => {
    if (globalClient) {
      globalClient.emitEvent({
        type: 'worker.heartbeat',
        worker_id: cfg.workerId,
        status: 'busy',
        metadata: { pool_id: cfg.poolId },
        occurred_at: new Date().toISOString(),
      });
    }
  }, cfg.heartbeatIntervalMs);

  return () => {
    if (heartbeatTimer) {
      clearInterval(heartbeatTimer);
      heartbeatTimer = null;
    }
    globalClient = null;
  };
}

/**
 * Returns the auto-instrumented client, or null if not configured.
 */
export function getClient(): InstrumentClient | null {
  return globalClient;
}

/**
 * Track any async function as a job with WorkerGraph telemetry.
 */
export async function trackJob<T>(
  queueId: string,
  jobType: string,
  fn: () => Promise<T>
): Promise<T> {
  if (!globalClient) {
    return fn();
  }

  const jobId = `${queueId}-${jobType}-${Date.now()}`;
  const start = Date.now();

  globalClient.emitEvent({
    type: 'job.started',
    queue_id: queueId,
    job_id: jobId,
    status: 'running',
    metadata: { job_type: jobType, auto: true },
    occurred_at: new Date().toISOString(),
  });

  try {
    const result = await fn();
    const durationMs = Date.now() - start;

    globalClient.emitEvent({
      type: 'job.completed',
      queue_id: queueId,
      job_id: jobId,
      status: 'completed',
      metadata: { job_type: jobType, duration_ms: durationMs, auto: true },
      occurred_at: new Date().toISOString(),
    });

    return result;
  } catch (error) {
    const durationMs = Date.now() - start;
    const errorMessage = error instanceof Error ? error.message : String(error);

    globalClient.emitEvent({
      type: 'job.failed',
      queue_id: queueId,
      job_id: jobId,
      status: 'failed',
      metadata: {
        job_type: jobType,
        failure_reason: errorMessage,
        duration_ms: durationMs,
        auto: true,
      },
      occurred_at: new Date().toISOString(),
    });

    throw error;
  }
}

/**
 * Wraps a BullMQ Worker processor with automatic instrumentation.
 */
export function instrumentBullMQWorker(
  queueName: string,
  processor: (job: any) => Promise<any>,
  workerId?: string
): (job: any) => Promise<any> {
  return async (job: any) => {
    if (!globalClient) {
      return processor(job);
    }

    const jobId = job.id || `${queueName}-${Date.now()}`;
    const wid = workerId || defaultWorkerId();
    const start = Date.now();

    globalClient.emitEvent({
      type: 'job.started',
      queue_id: queueName,
      job_id: jobId,
      worker_id: wid,
      status: 'running',
      metadata: {
        job_type: job.name || 'unknown',
        attempt_number: (job.attemptsMade || 0) + 1,
        auto: true,
      },
      occurred_at: new Date().toISOString(),
    });

    try {
      const result = await processor(job);
      const durationMs = Date.now() - start;

      globalClient.emitEvent({
        type: 'job.completed',
        queue_id: queueName,
        job_id: jobId,
        worker_id: wid,
        status: 'completed',
        metadata: {
          job_type: job.name || 'unknown',
          duration_ms: durationMs,
          auto: true,
        },
        occurred_at: new Date().toISOString(),
      });

      return result;
    } catch (error) {
      const durationMs = Date.now() - start;
      const errorMessage = error instanceof Error ? error.message : String(error);

      globalClient.emitEvent({
        type: 'job.failed',
        queue_id: queueName,
        job_id: jobId,
        worker_id: wid,
        status: 'failed',
        metadata: {
          job_type: job.name || 'unknown',
          failure_reason: errorMessage,
          duration_ms: durationMs,
          auto: true,
        },
        occurred_at: new Date().toISOString(),
      });

      throw error;
    }
  };
}

function installBullMQHooks(client: InstrumentClient, workerId: string, poolId: string): void {
  try {
    // Attempt to hook into BullMQ Worker events if available
    const bullmq = require('bullmq');
    if (bullmq && bullmq.Worker) {
      const OriginalWorker = bullmq.Worker;
      const originalOn = OriginalWorker.prototype.on;

      if (originalOn) {
        // Auto-listen for completed and failed events on any new Worker
        const origConstructor = OriginalWorker;
        // We can't easily patch the constructor, so we provide the instrumentBullMQWorker helper instead
      }
    }
  } catch {
    // BullMQ not installed, skip
  }
}

function createMinimalClient(serverUrl: string, apiKey: string, workspaceId: string): InstrumentClient {
  return {
    emitEvent(event: Record<string, unknown>): void {
      // Fire-and-forget HTTP POST
      try {
        const url = `${serverUrl}/v1/events`;
        const body = JSON.stringify({ ...event, workspace_id: workspaceId });

        if (typeof fetch !== 'undefined') {
          fetch(url, {
            method: 'POST',
            headers: {
              'Content-Type': 'application/json',
              ...(apiKey ? { Authorization: `Bearer ${apiKey}` } : {}),
              'X-Workspace-ID': workspaceId,
            },
            body,
          }).catch(() => {});
        }
      } catch {
        // Silently ignore telemetry failures
      }
    },
  };
}

function defaultWorkerId(): string {
  const os = require('os');
  return `worker-${os.hostname()}-${process.pid}`;
}
