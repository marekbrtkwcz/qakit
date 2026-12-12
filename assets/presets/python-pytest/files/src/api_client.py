"""Typed HTTP API client for contract testing."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

import httpx


@dataclass(frozen=True)
class HealthStatus:
    status: str
    version: str


class ContractError(ValueError):
    """Raised when an API payload violates the expected response contract."""


def parse_health(response: httpx.Response) -> HealthStatus:
    """Validate a /health response against the contract (shared by sync and async)."""
    response.raise_for_status()

    payload: Any = response.json()
    if not isinstance(payload, dict):
        raise ContractError("expected JSON object from /health")

    status = payload.get("status")
    version = payload.get("version")
    if not isinstance(status, str) or not status.strip():
        raise ContractError("missing or empty string field 'status'")
    if not isinstance(version, str) or not version.strip():
        raise ContractError("missing or empty string field 'version'")

    return HealthStatus(status=status, version=version)


def fetch_health(client: httpx.Client) -> HealthStatus:
    """Call GET /health and validate the response contract."""
    return parse_health(client.get("/health"))


async def fetch_health_async(client: httpx.AsyncClient) -> HealthStatus:
    """Async variant of fetch_health for httpx.AsyncClient."""
    return parse_health(await client.get("/health"))
