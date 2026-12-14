"""Correlation headers for API tests so CI failures link directly to backend logs."""

from __future__ import annotations

import re
import secrets


def make_correlation_headers(test_name: str) -> dict[str, str]:
    """Return X-Request-ID and W3C traceparent headers for a test case."""
    trace_id = secrets.token_hex(16)
    span_id = secrets.token_hex(8)
    slug = re.sub(r"[^a-z0-9]+", "-", test_name.lower()).strip("-")[:32] or "test"
    return {
        "X-Request-ID": f"py-{slug}-{span_id}",
        "traceparent": f"00-{trace_id}-{span_id}-01",
    }
