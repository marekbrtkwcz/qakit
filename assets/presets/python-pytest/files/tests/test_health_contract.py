"""Starter deterministic contract tests for /health."""

from __future__ import annotations

from collections.abc import Callable
from typing import Any

import httpx
import pytest

from src.api_client import ContractError, HealthStatus, fetch_health
from tests.http_mocks import Handler, route

MakeClient = Callable[[Handler], httpx.Client]


def test_cp01_health_returns_valid_contract(make_client: MakeClient) -> None:
    client = make_client(route("/health", 200, {"status": "ok", "version": "1.0.0"}))
    assert fetch_health(client) == HealthStatus(status="ok", version="1.0.0")


@pytest.mark.parametrize(
    "payload",
    [
        {"status": "", "version": "1.0.0"},
        {"status": "ok"},
        {"version": "1.0.0"},
        {"status": "ok", "version": "   "},
        ["not", "an", "object"],
    ],
    ids=["empty-status", "missing-version", "missing-status", "blank-version", "non-object"],
)
def test_nb01_health_rejects_invalid_payload(make_client: MakeClient, payload: Any) -> None:
    client = make_client(route("/health", 200, payload))
    with pytest.raises(ContractError):
        fetch_health(client)


def test_nb02_health_raises_on_server_error(make_client: MakeClient) -> None:
    client = make_client(route("/health", 503, {"status": "unavailable"}))
    with pytest.raises(httpx.HTTPStatusError):
        fetch_health(client)
