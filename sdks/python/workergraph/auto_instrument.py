"""WorkerGraph Python Auto-Instrumentation.

Zero-config instrumentation for Celery, RQ, and Django-Q.
Install the SDK and call ``auto_instrument()`` at application startup
to automatically capture all job lifecycle events.

Usage::

    from workergraph import auto_instrument

    # One-line setup — reads config from environment variables
    auto_instrument()
"""

import logging
import os
import threading
import time
from datetime import datetime, timezone
from typing import Any, Optional

logger = logging.getLogger("workergraph.auto_instrument")

_global_client = None
_heartbeat_thread = None
_shutdown_event = threading.Event()


def auto_instrument(
    server_url: Optional[str] = None,
    api_key: Optional[str] = None,
    workspace_id: Optional[str] = None,
    worker_id: Optional[str] = None,
    pool_id: Optional[str] = None,
) -> None:
    """Set up zero-config WorkerGraph instrumentation.

    Reads configuration from environment variables if not provided:
      - WORKERGRAPH_SERVER_URL (default: http://localhost:8080)
      - WORKERGRAPH_API_KEY
      - WORKERGRAPH_WORKSPACE_ID (default: default)
      - WORKERGRAPH_WORKER_ID (default: hostname-pid)
      - WORKERGRAPH_POOL_ID (default: default-pool)
    """
    global _global_client

    from workergraph.client import Client

    _server_url = server_url or os.environ.get("WORKERGRAPH_SERVER_URL", "http://localhost:8080")
    _api_key = api_key or os.environ.get("WORKERGRAPH_API_KEY", "")
    _workspace_id = workspace_id or os.environ.get("WORKERGRAPH_WORKSPACE_ID", "default")
    _worker_id = worker_id or os.environ.get("WORKERGRAPH_WORKER_ID", _default_worker_id())
    _pool_id = pool_id or os.environ.get("WORKERGRAPH_POOL_ID", "default-pool")

    _global_client = Client(
        server_url=_server_url,
        api_key=_api_key,
        workspace_id=_workspace_id,
    )

    _install_celery_hooks(_global_client, _worker_id, _pool_id)
    _install_rq_hooks(_global_client, _worker_id, _pool_id)
    _start_heartbeat(_global_client, _worker_id, _pool_id)

    logger.info("WorkerGraph auto-instrumentation active (server=%s, worker=%s)", _server_url, _worker_id)


def shutdown() -> None:
    """Stop auto-instrumentation and heartbeat."""
    global _global_client
    _shutdown_event.set()
    _global_client = None


def get_client() -> Optional[Any]:
    """Return the auto-instrumented client, or None."""
    return _global_client


def _install_celery_hooks(client: Any, worker_id: str, pool_id: str) -> None:
    """Install Celery signal hooks for automatic task lifecycle tracking."""
    try:
        from celery.signals import (
            task_prerun,
            task_postrun,
            task_failure,
            task_retry,
        )

        @task_prerun.connect
        def on_task_prerun(sender=None, task_id=None, task=None, **kwargs):
            try:
                client.emit_event({
                    "type": "job.started",
                    "queue_id": getattr(task, "queue", "celery") or "celery",
                    "job_id": task_id,
                    "worker_id": worker_id,
                    "status": "running",
                    "metadata": {
                        "job_type": task.name if task else "unknown",
                        "auto": True,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit task_prerun", exc_info=True)

        @task_postrun.connect
        def on_task_postrun(sender=None, task_id=None, task=None, state=None, **kwargs):
            try:
                status = "completed" if state == "SUCCESS" else "failed"
                client.emit_event({
                    "type": f"job.{status}",
                    "queue_id": getattr(task, "queue", "celery") or "celery",
                    "job_id": task_id,
                    "worker_id": worker_id,
                    "status": status,
                    "metadata": {
                        "job_type": task.name if task else "unknown",
                        "auto": True,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit task_postrun", exc_info=True)

        @task_failure.connect
        def on_task_failure(sender=None, task_id=None, exception=None, **kwargs):
            try:
                client.emit_event({
                    "type": "job.failed",
                    "job_id": task_id,
                    "worker_id": worker_id,
                    "status": "failed",
                    "metadata": {
                        "failure_reason": str(exception) if exception else "unknown",
                        "auto": True,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit task_failure", exc_info=True)

        @task_retry.connect
        def on_task_retry(sender=None, request=None, reason=None, **kwargs):
            try:
                client.emit_event({
                    "type": "job.retry",
                    "job_id": request.id if request else "unknown",
                    "worker_id": worker_id,
                    "status": "retrying",
                    "metadata": {
                        "retry_reason": str(reason) if reason else "unknown",
                        "auto": True,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit task_retry", exc_info=True)

        logger.info("Celery signal hooks installed")
    except ImportError:
        logger.debug("Celery not installed, skipping signal hooks")


def _install_rq_hooks(client: Any, worker_id: str, pool_id: str) -> None:
    """Install RQ (Redis Queue) hooks for automatic job tracking."""
    try:
        import rq

        original_perform = rq.job.Job.perform

        def instrumented_perform(self):
            job_id = self.id
            queue_name = self.origin or "default"

            try:
                client.emit_event({
                    "type": "job.started",
                    "queue_id": queue_name,
                    "job_id": job_id,
                    "worker_id": worker_id,
                    "status": "running",
                    "metadata": {
                        "job_type": self.func_name or "unknown",
                        "auto": True,
                    },
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit RQ job.started", exc_info=True)

            try:
                result = original_perform(self)
                try:
                    client.emit_event({
                        "type": "job.completed",
                        "queue_id": queue_name,
                        "job_id": job_id,
                        "worker_id": worker_id,
                        "status": "completed",
                        "metadata": {"job_type": self.func_name or "unknown", "auto": True},
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug("Failed to emit RQ job.completed", exc_info=True)
                return result
            except Exception as exc:
                try:
                    client.emit_event({
                        "type": "job.failed",
                        "queue_id": queue_name,
                        "job_id": job_id,
                        "worker_id": worker_id,
                        "status": "failed",
                        "metadata": {
                            "job_type": self.func_name or "unknown",
                            "failure_reason": str(exc),
                            "auto": True,
                        },
                        "occurred_at": datetime.now(timezone.utc).isoformat(),
                    })
                except Exception:
                    logger.debug("Failed to emit RQ job.failed", exc_info=True)
                raise

        rq.job.Job.perform = instrumented_perform
        logger.info("RQ hooks installed")
    except ImportError:
        logger.debug("RQ not installed, skipping hooks")


def _start_heartbeat(client: Any, worker_id: str, pool_id: str) -> None:
    """Start background heartbeat thread."""
    global _heartbeat_thread

    def heartbeat_loop():
        interval = int(os.environ.get("WORKERGRAPH_HEARTBEAT_INTERVAL", "30"))
        while not _shutdown_event.wait(timeout=interval):
            try:
                client.emit_event({
                    "type": "worker.heartbeat",
                    "worker_id": worker_id,
                    "status": "busy",
                    "metadata": {"pool_id": pool_id},
                    "occurred_at": datetime.now(timezone.utc).isoformat(),
                })
            except Exception:
                logger.debug("Failed to emit heartbeat", exc_info=True)

    _heartbeat_thread = threading.Thread(target=heartbeat_loop, daemon=True, name="wg-heartbeat")
    _heartbeat_thread.start()


def _default_worker_id() -> str:
    import socket
    try:
        hostname = socket.gethostname()
    except Exception:
        hostname = "unknown"
    return f"worker-{hostname}-{os.getpid()}"
