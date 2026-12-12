"""Async contract tests: httpx.AsyncClient over MockTransport, run by anyio's pytest plugin."""

from __future__ import annotations

import httpx
import pytest

from src.api_client import ContractError, HealthStatus, fetch_health_async
from tests.http_mocks import BASE_URL, Handler, route

pytestmark = pytest.mark.anyio


def _async_client(handler: Handler) -> httpx.AsyncClient:
    return httpx.AsyncClient(base_url=BASE_URL, transport=httpx.MockTransport(handler), timeout=5.0)


async def test_cp02_async_health_returns_valid_contract() -> None:
    async with _async_client(route("/health", 200, {"status": "ok", "version": "2.0.0"})) as client:
        assert await fetch_health_async(client) == HealthStatus(status="ok", version="2.0.0")


async def test_nb03_async_health_rejects_invalid_payload() -> None:
    async with _async_client(route("/health", 200, {"status": "ok"})) as client:
        with pytest.raises(ContractError):
            await fetch_health_async(client)
