"""Security regression baseline (qa-security-reg) for python-pytest.

Enforces the QAKIT_SEC_ALLOWLIST kill switch (exact scheme://host[:port] origin
matching, never follows redirects) and provides:
  - Static secret hygiene scan across tests/
  - Baseline security-header check (skipped unless API_BASE_URL is configured)
  - Configurable BOLA/IDOR, BFLA, and Mass Assignment probes gated by
    QAKIT_SEC_TOKEN + QAKIT_SEC_CONTROL_URL
"""

from __future__ import annotations

import base64
import json
import os
import re
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit

import httpx
import pytest

_SECRET_PATTERNS: tuple[tuple[str, re.Pattern[str]], ...] = (
    ("AWS Access Key", re.compile(r"\bAKIA[0-9A-Z]{16}\b")),
    ("GitHub PAT", re.compile(r"\bgh[pousr]_[A-Za-z0-9_]{20,}\b")),
    ("Private Key", re.compile(r"-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----")),
)


def _origin(raw_url: str) -> str:
    parsed = urlsplit(raw_url.strip())
    if not parsed.scheme or not parsed.netloc:
        pytest.fail(f"KILL SWITCH: invalid target URL {raw_url!r}")
    return f"{parsed.scheme.lower()}://{parsed.netloc.lower()}"


def _assert_allowed_origin(target_url: str) -> None:
    """Block any security probe whose origin is not explicitly allowlisted."""
    target_origin = _origin(target_url)
    raw_allowlist = os.environ.get("QAKIT_SEC_ALLOWLIST", "").strip()
    if not raw_allowlist:
        if target_origin == "http://localhost:3000":
            return
        # qakit-optin: env=QAKIT_SEC_ALLOWLIST reason="allowlisted targets only"
        pytest.skip(
            f"Security regression tests skipped: target origin {target_origin!r} "
            "is not the local default and QAKIT_SEC_ALLOWLIST is not set."
        )

    allowed: set[str] = set()
    for entry in raw_allowlist.split(","):
        cleaned = entry.strip()
        if not cleaned:
            continue
        parsed = urlsplit(cleaned)
        if parsed.scheme and parsed.netloc:
            allowed.add(f"{parsed.scheme.lower()}://{parsed.netloc.lower()}")

    if target_origin not in allowed:
        pytest.fail(
            f"KILL SWITCH: target origin {target_origin!r} is not in "
            f"QAKIT_SEC_ALLOWLIST ({raw_allowlist!r})"
        )


def _probe_headers() -> dict[str, str]:
    headers: dict[str, str] = {}
    has_auth = False
    raw_headers = os.environ.get("QAKIT_SEC_HEADERS", "").strip()
    if raw_headers:
        loaded: Any = json.loads(raw_headers)
        if isinstance(loaded, dict):
            for key, val in loaded.items():
                if isinstance(key, str) and isinstance(val, str):
                    if key.lower() == "authorization":
                        has_auth = True
                    headers[key] = val
    token = os.environ.get("QAKIT_SEC_TOKEN", "").strip()
    if token and not has_auth:
        headers["Authorization"] = f"Bearer {token}"
    return headers


def _sec_client() -> httpx.Client:
    # Never follow redirects: a 3xx could silently escape QAKIT_SEC_ALLOWLIST.
    return httpx.Client(follow_redirects=False, timeout=10.0)


def _require_probe_setup(url_env: str) -> tuple[str, dict[str, str]]:
    probe_url = os.environ.get(url_env, "").strip()
    if not probe_url:
        # qakit-optin: env=QAKIT_SEC_BOLA_URL,QAKIT_SEC_BFLA_URL,QAKIT_SEC_MA_URL reason="probe"
        pytest.skip(f"Security probe {url_env} is not set (qa-security-reg)")
    headers = _probe_headers()
    if not any(k.lower() == "authorization" for k in headers):
        # qakit-optin: env=QAKIT_SEC_TOKEN reason="probes need the identity under test"
        pytest.skip(f"Security probe {url_env} skipped: QAKIT_SEC_TOKEN is not set")
    control_url = os.environ.get("QAKIT_SEC_CONTROL_URL", "").strip()
    if not control_url:
        # qakit-optin: env=QAKIT_SEC_CONTROL_URL reason="probes need a control endpoint"
        pytest.skip(f"Security probe {url_env} skipped: QAKIT_SEC_CONTROL_URL is not set")

    _assert_allowed_origin(control_url)
    _assert_allowed_origin(probe_url)

    with _sec_client() as client:
        control = client.get(control_url, headers=headers)
        if not (200 <= control.status_code < 400):
            pytest.fail(
                f"Control endpoint {control_url!r} returned {control.status_code} "
                "(expected 2xx/3xx so probe denials are verifiable)"
            )
    return probe_url, headers


def test_sec01_no_live_secrets_in_test_sources() -> None:
    """Static hygiene gate: test files must never embed live keys or tokens."""
    tests_dir = Path(__file__).resolve().parent
    for path in sorted(tests_dir.rglob("*.py")):
        if path.name == Path(__file__).name:
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        for label, pattern in _SECRET_PATTERNS:
            assert pattern.search(text) is None, f"Potential {label} found in {path.name}"


def test_sec02_baseline_security_headers() -> None:
    """Target API must return X-Content-Type-Options: nosniff and safe CORS/Server headers."""
    base_url = os.environ.get("API_BASE_URL", "").strip()
    if not base_url:
        # qakit-optin: env=API_BASE_URL reason="live probe runs once configured"
        pytest.skip("API_BASE_URL is not set; live security-header probe skipped")
    target = f"{base_url.rstrip('/')}/health"
    _assert_allowed_origin(target)
    with _sec_client() as client:
        response = client.get(target, headers={"Origin": "https://evil.example"})
    assert response.headers.get("x-content-type-options", "").lower() == "nosniff"
    assert not response.headers.get("server", ""), "Unexpected Server header disclosure"
    acao = response.headers.get("access-control-allow-origin", "")
    acac = response.headers.get("access-control-allow-credentials", "").lower() == "true"
    assert not (acac and acao in ("https://evil.example", "*")), (
        f"CORS reflects untrusted origin {acao!r} with Access-Control-Allow-Credentials: true"
    )


def test_sec03_bola_idor_cross_user_denied() -> None:
    """BOLA/IDOR: cross-user resource access must return exactly 403 or 404."""
    probe_url, headers = _require_probe_setup("QAKIT_SEC_BOLA_URL")
    with _sec_client() as client:
        response = client.get(probe_url, headers=headers)
    assert response.status_code in (403, 404), (
        f"BOLA probe {probe_url!r} returned {response.status_code}, expected 403 or 404"
    )


def test_sec04_bfla_privileged_function_denied() -> None:
    """BFLA: calling a privileged endpoint must return exactly 403 or 404."""
    probe_url, headers = _require_probe_setup("QAKIT_SEC_BFLA_URL")
    method = os.environ.get("QAKIT_SEC_BFLA_METHOD", "POST").strip().upper() or "POST"
    with _sec_client() as client:
        response = client.request(method, probe_url, headers=headers)
    assert response.status_code in (403, 404), (
        f"BFLA probe {method} {probe_url!r} returned {response.status_code}, expected 403 or 404"
    )


def test_sec05_mass_assignment_rejected_or_ignored() -> None:
    """Mass Assignment: elevated fields must be rejected or ignored (never 5xx)."""
    probe_url, headers = _require_probe_setup("QAKIT_SEC_MA_URL")
    raw_fields = os.environ.get("QAKIT_SEC_MA_FIELDS", "").strip()
    parsed_fields: Any = (
        json.loads(raw_fields) if raw_fields else {"role": "admin", "isAdmin": True}
    )
    if not isinstance(parsed_fields, dict):
        pytest.fail("QAKIT_SEC_MA_FIELDS must be a JSON object")
    fields: dict[str, Any] = parsed_fields

    with _sec_client() as client:
        response = client.post(probe_url, headers=headers, json=fields)
    assert response.status_code < 500, (
        f"Mass Assignment probe {probe_url!r} returned {response.status_code} (5xx is not a pass)"
    )
    if 200 <= response.status_code < 300 and response.content:
        try:
            body: Any = response.json()
        except ValueError:
            body = None
        if isinstance(body, dict):
            for key, expected in fields.items():
                assert body.get(key) != expected, (
                    f"Mass Assignment accepted elevated field {key!r}={expected!r}"
                )


def test_sec06_jwt_alg_none_rejected() -> None:
    """JWT: unsigned alg:none tokens must be rejected with 401."""
    jwt_url = os.environ.get("QAKIT_SEC_JWT_URL", "").strip()
    if not jwt_url:
        # qakit-optin: env=QAKIT_SEC_JWT_URL reason="probe runs once configured"
        pytest.skip("Security probe QAKIT_SEC_JWT_URL is not set (qa-security-reg)")
    _assert_allowed_origin(jwt_url)
    hdr = base64.urlsafe_b64encode(b'{"alg":"none","typ":"JWT"}').decode("ascii").rstrip("=")
    pay = (
        base64.urlsafe_b64encode(b'{"sub":"admin","role":"admin"}')
        .decode("ascii")
        .rstrip("=")
    )
    with _sec_client() as client:
        response = client.get(jwt_url, headers={"Authorization": f"Bearer {hdr}.{pay}."})
    assert response.status_code == 401, (
        f"JWT alg:none probe {jwt_url!r} returned {response.status_code}, expected 401"
    )


def test_sec07_ssrf_metadata_blocked() -> None:
    """SSRF: cloud metadata addresses must be rejected with 400/403/422."""
    ssrf_url = os.environ.get("QAKIT_SEC_SSRF_URL", "").strip()
    if not ssrf_url:
        # qakit-optin: env=QAKIT_SEC_SSRF_URL reason="probe runs once configured"
        pytest.skip("Security probe QAKIT_SEC_SSRF_URL is not set (qa-security-reg)")
    _assert_allowed_origin(ssrf_url)
    param = os.environ.get("QAKIT_SEC_SSRF_PARAM", "").strip() or "url"
    with _sec_client() as client:
        response = client.post(
            ssrf_url,
            headers=_probe_headers(),
            json={param: "http://169.254.169.254/latest/meta-data/"},
        )
    assert response.status_code in (400, 403, 422), (
        f"SSRF probe {ssrf_url!r} returned {response.status_code}, expected 400/403/422"
    )


def test_sec08_rate_limit_enforced() -> None:
    """Rate Limiting: burst traffic must trigger 429 or RateLimit-* headers."""
    rl_url = os.environ.get("QAKIT_SEC_RATELIMIT_URL", "").strip()
    if not rl_url:
        # qakit-optin: env=QAKIT_SEC_RATELIMIT_URL reason="probe runs once configured"
        pytest.skip("Security probe QAKIT_SEC_RATELIMIT_URL is not set (qa-security-reg)")
    _assert_allowed_origin(rl_url)
    raw_burst = os.environ.get("QAKIT_SEC_RATELIMIT_BURST", "").strip()
    burst = int(raw_burst) if raw_burst.isdigit() and int(raw_burst) > 0 else 20
    headers = _probe_headers()
    saw_429 = False
    saw_header = False
    with _sec_client() as client:
        for _ in range(burst):
            response = client.get(rl_url, headers=headers)
            if response.status_code == 429:
                saw_429 = True
            if (
                response.headers.get("ratelimit-limit")
                or response.headers.get("x-ratelimit-limit")
                or response.headers.get("retry-after")
            ):
                saw_header = True
            if saw_429:
                break
    assert saw_429 or saw_header, (
        f"Rate Limiting: no 429 or RateLimit-* header observed across {burst} requests"
    )
