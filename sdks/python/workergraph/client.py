"""WorkerGraph Python SDK client with retry logic, pagination, and typed models."""

import json
import time
import logging
from dataclasses import dataclass, field
from typing import Any, Callable, Dict, List, Optional
from urllib.request import Request, urlopen
from urllib.error import URLError, HTTPError
from urllib.parse import urlencode

logger = logging.getLogger("workergraph")

VERSION = "1.0.0"


@dataclass
class Config:
    """SDK configuration."""
    server_url: str
    api_key: str = ""
    workspace_id: str = ""
    timeout: int = 10
    max_retries: int = 3
    retry_delay: float = 1.0


@dataclass
class Queue:
    id: str
    name: str = ""
    status: str = ""
    risk_score: float = 0.0
    backlog_depth: int = 0
    retry_rate: float = 0.0
    technology: str = ""
    environment: str = ""


@dataclass
class Incident:
    id: str
    inc_type: str = ""
    severity: str = ""
    status: str = ""
    queue_ids: List[str] = field(default_factory=list)
    fingerprint: str = ""
    cluster_id: str = ""


@dataclass
class SLO:
    id: str
    name: str = ""
    queue_id: str = ""
    metric: str = ""
    target: float = 0.0
    window: str = ""


class PaginatedResponse:
    """Wrapper for paginated API responses."""
    def __init__(self, data: list, meta: dict = None):
        self.data = data
        self.meta = meta or {}

    def __iter__(self):
        return iter(self.data)

    def __len__(self):
        return len(self.data)


class WorkerGraphError(Exception):
    """Base exception for SDK errors."""
    def __init__(self, message: str, status_code: int = 0):
        super().__init__(message)
        self.status_code = status_code


class Client:
    """WorkerGraph API client with retry logic and pagination helpers."""

    def __init__(self, config: Config):
        if not config.server_url:
            raise ValueError("server_url is required")
        self.config = config
        self._base_url = config.server_url.rstrip("/")

    def list_queues(self, status: str = "", limit: int = 0, offset: int = 0) -> PaginatedResponse:
        params = {}
        if status:
            params["status"] = status
        if limit:
            params["limit"] = str(limit)
        if offset:
            params["offset"] = str(offset)
        data = self._get("/v1/queues", params)
        queues = [Queue(**q) if isinstance(q, dict) else q for q in data.get("data", [])]
        return PaginatedResponse(queues)

    def get_queue(self, queue_id: str) -> Queue:
        data = self._get(f"/v1/queues/{queue_id}")
        return Queue(**data.get("data", {}))

    def list_incidents(self, status: str = "", severity: str = "", limit: int = 0) -> PaginatedResponse:
        params = {}
        if status:
            params["status"] = status
        if severity:
            params["severity"] = severity
        if limit:
            params["limit"] = str(limit)
        data = self._get("/v1/incidents", params)
        incidents = [Incident(**i) if isinstance(i, dict) else i for i in data.get("data", [])]
        return PaginatedResponse(incidents)

    def get_incident(self, incident_id: str) -> Incident:
        data = self._get(f"/v1/incidents/{incident_id}")
        return Incident(**data.get("data", {}))

    def list_incident_clusters(self) -> PaginatedResponse:
        data = self._get("/v1/incidents/clusters")
        return PaginatedResponse(data.get("data", []))

    def create_deployment(self, service: str, sha: str, environment: str = "", source: str = "python-sdk") -> dict:
        return self._post("/v1/deployments", {
            "service": service,
            "sha": sha,
            "environment": environment,
            "source": source,
            "workspace_id": self.config.workspace_id,
        })

    def list_slos(self) -> PaginatedResponse:
        data = self._get("/v1/slos")
        return PaginatedResponse(data.get("data", []))

    def create_slo(self, name: str, queue_id: str, metric: str, target: float, window: str = "7d") -> dict:
        return self._post("/v1/slos", {
            "name": name,
            "queue_id": queue_id,
            "metric": metric,
            "target": target,
            "window": window,
        })

    def health(self) -> dict:
        return self._get("/health")

    def _get(self, path: str, params: dict = None) -> dict:
        url = self._base_url + path
        if params:
            url += "?" + urlencode(params)
        return self._request("GET", url)

    def _post(self, path: str, body: dict) -> dict:
        url = self._base_url + path
        return self._request("POST", url, body)

    def _request(self, method: str, url: str, body: dict = None) -> dict:
        last_error = None
        for attempt in range(self.config.max_retries):
            try:
                data = json.dumps(body).encode() if body else None
                req = Request(url, data=data, method=method)
                req.add_header("Content-Type", "application/json")
                req.add_header("User-Agent", f"workergraph-sdk-python/{VERSION}")
                if self.config.api_key:
                    req.add_header("Authorization", f"Bearer {self.config.api_key}")
                if self.config.workspace_id:
                    req.add_header("X-Workspace-ID", self.config.workspace_id)

                with urlopen(req, timeout=self.config.timeout) as resp:
                    return json.loads(resp.read().decode())
            except HTTPError as e:
                if e.code < 500:
                    raise WorkerGraphError(str(e), e.code)
                last_error = e
            except URLError as e:
                last_error = e

            if attempt < self.config.max_retries - 1:
                time.sleep(self.config.retry_delay * (2 ** attempt))

        raise WorkerGraphError(f"request failed after {self.config.max_retries} retries: {last_error}")
