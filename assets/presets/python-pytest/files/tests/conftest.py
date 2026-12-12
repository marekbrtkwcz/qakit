"""Shared offline fixtures: mocked httpx clients that never touch the network."""

from __future__ import annotations

from collections.abc import Callable, Iterator

import httpx
import pytest

from tests.http_mocks import BASE_URL, Handler


@pytest.fixture
def make_client() -> Iterator[Callable[[Handler], httpx.Client]]:
    """Factory for sync clients over httpx.MockTransport; closed after the test."""
    clients: list[httpx.Client] = []

    def factory(handler: Handler) -> httpx.Client:
        client = httpx.Client(
            base_url=BASE_URL, transport=httpx.MockTransport(handler), timeout=5.0
        )
        clients.append(client)
        return client

    yield factory
    for client in clients:
        client.close()


@pytest.fixture
def anyio_backend() -> str:
    """Run @pytest.mark.anyio tests on asyncio only (anyio ships with httpx)."""
    return "asyncio"
