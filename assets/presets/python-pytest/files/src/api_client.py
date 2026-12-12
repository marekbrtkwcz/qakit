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


def fetch_health(client: httpx.Client) -> HealthStatus:
    """Call GET /health and validate the response contract."""
    response = client.get("/health")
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
