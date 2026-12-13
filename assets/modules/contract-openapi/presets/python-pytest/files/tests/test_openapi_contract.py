"""Starter OpenAPI contract test (repository-owned, managed: false).

Run against a live service:
    API_BASE_URL=http://localhost:8000 OPENAPI_SPEC_URL=http://localhost:8000/openapi.json pytest tests/test_openapi_contract.py
Or run Schemathesis directly from CLI:
    schemathesis run openapi.example.yaml --url http://localhost:8000 --checks all
"""

import os
import urllib.request

import pytest

API_BASE_URL = os.getenv("API_BASE_URL", "").rstrip("/")
OPENAPI_SPEC_URL = os.getenv("OPENAPI_SPEC_URL", "")


# qakit-optin: env=API_BASE_URL,OPENAPI_SPEC_URL reason="live OpenAPI contract check runs when target service URLs are configured"
@pytest.mark.skipif(
    not (API_BASE_URL and OPENAPI_SPEC_URL),
    reason="Set API_BASE_URL and OPENAPI_SPEC_URL to run live OpenAPI contract checks",
)
def test_openapi_spec_is_reachable() -> None:
    with urllib.request.urlopen(OPENAPI_SPEC_URL, timeout=10) as resp:
        assert resp.status == 200
        body = resp.read().decode("utf-8")
        assert "openapi" in body
        assert "/health" in body
