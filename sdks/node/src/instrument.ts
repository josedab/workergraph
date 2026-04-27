/**
 * WorkerGraph Node.js Worker Instrumentation
 *
 * Provides BullMQ worker wrappers and generic job processor middleware
 * for automatic telemetry emission to WorkerGraph.
 *
 * Usage (BullMQ):
 *   import { Client } from './index';
 *   import { instrumentBullMQ } from './instrument';
 *
 *   const client = new Client({ serverUrl: 'http://localhost:8080' });
 *   const worker = instrumentBullMQ(client, 'emails', async (job) => {
 *     await sendEmail(job.data);
 *   });
 */

interface InstrumentClient {
  emitEvent(event: {
    type: string;
    queue_id?: string;
    job_id?: string;
    worker_id?: string;
    status?: string;
    metadata?: Record<string, unknown>;
    occurred_at: string;
  }): Promise<void> | void;
}

interface JobContext {
  id: string;
  queueId: string;
  jobType: string;
  attemptNumber?: number;
  data?: unknown;
  traceId?: string;
}

type JobHandler = (ctx: JobContext) => Promise<void>;

/**
 * Wraps a job handler with WorkerGraph instrumentation.
 * Emits job.started, job.completed, and job.failed events automatically.
 * Adds <1ms overhead per job.
 */
export function instrumentJob(
  client: InstrumentClient,
  queueId: string,
  handler: JobHandler
): JobHandler {
  return async (ctx: JobContext) => {
    const start = Date.now();
    ctx.queueId = ctx.queueId || queueId;
    ctx.attemptNumber = ctx.attemptNumber || 1;

    client.emitEvent({
      type: "job.started",
      queue_id: ctx.queueId,
      job_id: ctx.id,
      status: "running",
      metadata: {
        job_type: ctx.jobType,
        attempt_number: ctx.attemptNumber,
        trace_id: ctx.traceId,
      },
      occurred_at: new Date().toISOString(),
    });

    try {
      await handler(ctx);
      const durationMs = Date.now() - start;

      client.emitEvent({
        type: "job.completed",
        queue_id: ctx.queueId,
        job_id: ctx.id,
        status: "completed",
        metadata: {
          job_type: ctx.jobType,
          duration_ms: durationMs,
          trace_id: ctx.traceId,
        },
        occurred_at: new Date().toISOString(),
      });
    } catch (error) {
      const durationMs = Date.now() - start;
      const errorMessage =
        error instanceof Error ? error.message : String(error);

      client.emitEvent({
        type: "job.failed",
        queue_id: ctx.queueId,
        job_id: ctx.id,
        status: "failed",
        metadata: {
          job_type: ctx.jobType,
          attempt_number: ctx.attemptNumber,
          failure_reason: errorMessage,
          duration_ms: durationMs,
          trace_id: ctx.traceId,
        },
        occurred_at: new Date().toISOString(),
      });
      throw error;
    }
  };
}

/**
 * Creates a BullMQ-compatible worker processor with WorkerGraph instrumentation.
 *
 *   const processor = instrumentBullMQ(client, 'emails', async (job) => {
 *     await sendEmail(job.data);
 *   });
 */
export function instrumentBullMQ(
  client: InstrumentClient,
  queueName: string,
  handler: (job: { id?: string; name: string; data: unknown; attemptsMade: number }) => Promise<void>
): (job: { id?: string; name: string; data: unknown; attemptsMade: number }) => Promise<void> {
  return async (job) => {
    const ctx: JobContext = {
      id: job.id || `job-${Date.now()}`,
      queueId: queueName,
      jobType: job.name,
      attemptNumber: job.attemptsMade + 1,
      data: job.data,
    };

    const instrumented = instrumentJob(client, queueName, async () => {
      await handler(job);
    });

    await instrumented(ctx);
  };
}

/**
 * Emits a worker heartbeat event.
 */
export function emitHeartbeat(
  client: InstrumentClient,
  workerId: string,
  poolId: string,
  status: string = "busy"
): void {
  client.emitEvent({
    type: "worker.heartbeat",
    worker_id: workerId,
    status,
    metadata: { pool_id: poolId },
    occurred_at: new Date().toISOString(),
  });
}

/**
 * Starts periodic heartbeat emission.
 */
export function startHeartbeat(
  client: InstrumentClient,
  workerId: string,
  poolId: string,
  intervalMs: number = 30000
): () => void {
  const timer = setInterval(() => {
    emitHeartbeat(client, workerId, poolId);
  }, intervalMs);

  return () => clearInterval(timer);
}
