"""Correlation headers for API tests so CI failures link directly to backend logs."""

from __future__ import annotations

import hashlib
import re


def make_correlation_headers(test_name: str, attempt: int = 1) -> dict[str, str]:
    """Return deterministic X-Request-ID and W3C traceparent headers derived
    from the test name and attempt number, so reruns reproduce the same IDs."""
    digest = hashlib.sha256(f"{test_name}#{attempt}".encode()).hexdigest()
    trace_id = digest[:32]
    span_id = digest[32:48]
    slug = re.sub(r"[^a-z0-9]+", "-", test_name.lower()).strip("-")[:32] or "test"
    return {
        "X-Request-ID": f"py-{slug}-{digest[48:56]}",
        "traceparent": f"00-{trace_id}-{span_id}-01",
    }
