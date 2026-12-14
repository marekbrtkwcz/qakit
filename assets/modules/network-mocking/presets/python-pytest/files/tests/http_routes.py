"""Deterministic external API mock transport for pytest (works with httpx or respx)."""

from __future__ import annotations

import httpx


def make_external_mock_transport(
    *,
    payment_status: int = 200,
    payment_body: dict[str, object] | None = None,
) -> httpx.MockTransport:
    """Return an httpx.MockTransport that fails closed on unexpected external URLs."""
    payload = payment_body or {"id": "pay_test_001", "status": "succeeded"}

    def handler(request: httpx.Request) -> httpx.Response:
        if request.url.host == "payments.example.test" and request.url.path == "/v1/charges":
            return httpx.Response(payment_status, json=payload)
        raise AssertionError(f"Unhandled outbound request in test: {request.method} {request.url}")

    return httpx.MockTransport(handler)
