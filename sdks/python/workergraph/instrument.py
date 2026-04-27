"""WorkerGraph Python Worker Instrumentation.

Provides Celery task decorators and generic job processor wrappers
for automatic telemetry emission to WorkerGraph.

Usage (Celery)::

    from workergraph.client import Client
    from workergraph.instrument import celery_instrument

    client = Client(server_url="http://localhost:8080")

    @celery_instrument(client, queue_id="emails")
    def send_email(to, subject, body):
        # Your task logic here
        ...
"""

import functools
import logging
import time
from datetime import datetime, timezone
from typing import Any, Callable, Optional

logger = logging.getLogger("workergraph.instrument")


def instrument_job(client: Any, queue_id: str, job_type: str = "") -> Callable:
    """Decorator that wraps a function with WorkerGraph instrumentation.

    Emits job.started, job.completed, and job.failed events automatically.
    Adds <1ms overhead per job.

    Args:
        client: WorkerGraph client instance.
        queue_id: Queue identifier for telemetry.
        job_type: Optional job type name. Defaults to function name.
    """

    def decorator(func: Callable) -> Callable:
        @functools.wraps(func)
        def wrapper(*args: Any, **kwargs: Any) -> Any:
            nonlocal job_type
            if not job_type:
                job_type = func.__name__

            job_id = f"{queue_id}:{job_type}:{int(time.time() * 1000)}"
            start = time.monotonic()
            now = datetime.now(timezone.utc).isoformat()

            try:
                client.emit_event({
                    "type": "job.started",
                    "queue_id": queue_id,
                    "job_id": job_id,
                    "status": "running",
                    "metadata": {"job_type": job_type},
                    "occurred_at": now,
                })
            except Exception:
                logger.debug("Failed to emit job.started", exc_info=True)

            try:
                result = func(*args, **kwargs)
                duration_ms = int((time.monotonic() - start) * 1000)

                try:
                    client.emit_event({
                        "type": "job.completed",
                        "queue_id": queue_id,
                        "job_id": job_id,
                        "status": "completed",
                        "metadata": {
                            "job_type": job_type,
                            "duration_ms": duration_ms,
                        },
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug("Failed to emit job.completed", exc_info=True)

                return result
            except Exception as exc:
                duration_ms = int((time.monotonic() - start) * 1000)

                try:
                    client.emit_event({
                        "type": "job.failed",
                        "queue_id": queue_id,
                        "job_id": job_id,
                        "status": "failed",
                        "metadata": {
                            "job_type": job_type,
                            "failure_reason": str(exc),
                            "duration_ms": duration_ms,
                        },
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug("Failed to emit job.failed", exc_info=True)

                raise

        return wrapper

    return decorator


def celery_instrument(
    client: Any,
    queue_id: str = "celery",
) -> Callable:
    """Celery task decorator for WorkerGraph instrumentation.

    Usage::

        @app.task
        @celery_instrument(client, queue_id="emails")
        def send_email(to, subject, body):
            ...

    Args:
        client: WorkerGraph client instance.
        queue_id: Queue identifier for telemetry.
    """

    def decorator(func: Callable) -> Callable:
        @functools.wraps(func)
        def wrapper(*args: Any, **kwargs: Any) -> Any:
            job_type = func.__name__
            job_id = f"{queue_id}:{job_type}:{int(time.time() * 1000)}"
            start = time.monotonic()

            # Extract Celery task context if available
            attempt = 1
            task_id = job_id
            try:
                from celery import current_task

                if current_task and current_task.request:
                    task_id = current_task.request.id or job_id
                    attempt = (current_task.request.retries or 0) + 1
            except ImportError:
                pass

            try:
                client.emit_event({
                    "type": "job.started",
                    "queue_id": queue_id,
                    "job_id": task_id,
                    "status": "running",
                    "metadata": {
                        "job_type": job_type,
                        "attempt_number": attempt,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit Celery job.started", exc_info=True)

            try:
                result = func(*args, **kwargs)
                duration_ms = int((time.monotonic() - start) * 1000)

                try:
                    client.emit_event({
                        "type": "job.completed",
                        "queue_id": queue_id,
                        "job_id": task_id,
                        "status": "completed",
                        "metadata": {
                            "job_type": job_type,
                            "duration_ms": duration_ms,
                        },
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug(
                        "Failed to emit Celery job.completed", exc_info=True
                    )

                return result
            except Exception as exc:
                duration_ms = int((time.monotonic() - start) * 1000)

                try:
                    client.emit_event({
                        "type": "job.failed",
                        "queue_id": queue_id,
                        "job_id": task_id,
                        "status": "failed",
                        "metadata": {
                            "job_type": job_type,
                            "attempt_number": attempt,
                            "failure_reason": str(exc),
                            "duration_ms": duration_ms,
                        },
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug(
                        "Failed to emit Celery job.failed", exc_info=True
                    )

                raise

        return wrapper

    return decorator


def emit_heartbeat(
    client: Any,
    worker_id: str,
    pool_id: str,
    status: str = "busy",
    occupancy: float = 0.0,
) -> None:
    """Emit a worker heartbeat event."""
    try:
        client.emit_event({
            "type": "worker.heartbeat",
            "worker_id": worker_id,
            "status": status,
            "metadata": {
                "pool_id": pool_id,
                "occupancy": occupancy,
            },
            "occurred_at": datetime.now(timezone.utc).isoformat(),
        })
    except Exception:
        logger.debug("Failed to emit heartbeat", exc_info=True)
