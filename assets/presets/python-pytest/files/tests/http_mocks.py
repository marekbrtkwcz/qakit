"""Offline HTTP helpers: JSON responses and single-route MockTransport handlers."""

from __future__ import annotations

import json
from collections.abc import Callable
from typing import Any

import httpx

BASE_URL = "https://api.example.test"

Handler = Callable[[httpx.Request], httpx.Response]


def json_response(status_code: int, body: Any) -> httpx.Response:
    """Build a JSON response with an explicit content type."""
    return httpx.Response(
        status_code=status_code,
        headers={"content-type": "application/json"},
        content=json.dumps(body).encode("utf-8"),
    )


def route(path: str, status_code: int, body: Any) -> Handler:
    """Serve one JSON response for `path`; any other path fails the test."""

    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == path, f"unexpected request to {request.url.path}"
        return json_response(status_code, body)

    return handler
