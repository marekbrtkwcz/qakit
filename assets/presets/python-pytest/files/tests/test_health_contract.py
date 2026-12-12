"""Starter deterministic contract tests for /health."""

from __future__ import annotations

import json
from collections.abc import Iterator
from typing import Any

import httpx
import pytest

from src.api_client import ContractError, HealthStatus, fetch_health


def _mock_client(status_code: int, body: Any) -> httpx.Client:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/health"
        return httpx.Response(
            status_code=status_code,
            headers={"content-type": "application/json"},
            content=json.dumps(body).encode("utf-8"),
        )

    return httpx.Client(
        base_url="https://api.example.test",
        transport=httpx.MockTransport(handler),
        timeout=5.0,
    )


@pytest.fixture
def ok_client() -> Iterator[httpx.Client]:
    with _mock_client(200, {"status": "ok", "version": "1.0.0"}) as client:
        yield client


def test_cp01_health_returns_valid_contract(ok_client: httpx.Client) -> None:
    result = fetch_health(ok_client)
    assert result == HealthStatus(status="ok", version="1.0.0")


@pytest.mark.parametrize(
    "payload",
    [
        {"status": "", "version": "1.0.0"},
        {"status": "ok"},
        {"version": "1.0.0"},
        ["not", "an", "object"],
    ],
    ids=["empty-status", "missing-version", "missing-status", "non-object"],
)
def test_nb01_health_rejects_invalid_payload(payload: Any) -> None:
    with _mock_client(200, payload) as client:
        with pytest.raises(ContractError):
            fetch_health(client)


def test_nb02_health_raises_on_server_error() -> None:
    with _mock_client(503, {"status": "unavailable"}) as client:
        with pytest.raises(httpx.HTTPStatusError):
            fetch_health(client)
