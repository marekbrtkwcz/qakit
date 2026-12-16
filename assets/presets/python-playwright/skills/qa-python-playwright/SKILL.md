---
name: qa-python-playwright
description: Engineering standards for Python + Playwright E2E — pytest-playwright fixtures, deterministic in-process stub pages, web-first expect() assertions, ruff/mypy gates, and green-twice verification.
---

# QA Python + Playwright (pytest-playwright)

## Environment
- Python 3.11+ via `uv` / `poetry` / `.venv` (same runner `qakit verify` picks). Install the browser once per machine: `playwright install chromium`.
- `BASE_URL` and credentials come from environment variables only; live-environment tests must check an allowlisted origin first.

## Hard Rules
- **Deterministic by default:** serve stub HTML from an in-process `http.server` on an ephemeral port (see `tests/conftest.py`). No external network in the default suite.
- **Web-first assertions:** `expect(locator).to_have_text(...)` / `to_be_visible()` — these retry automatically. `page.wait_for_timeout(...)` is banned.
- **Resilient locators:** `get_by_role`, `get_by_label`, `get_by_test_id` — never `.nth(...)`, never XPath, never auto-generated CSS ids.
- **Page Objects in `tests/pages/`** for anything reused across specs; keep business assertions out of locator getters.
- **Fixtures over globals:** `page`/`context` come from `pytest-playwright`; teardown via `yield` fixtures and `tmp_path`, never manual `try/finally`.

## Anti-Flakiness Bans
- No `time.sleep(...)`; no `random` data without a seeded `random.Random(seed)`.
- No empty `except: pass` — use `pytest.raises(...)` for expected errors.
- No test without an `expect(...)`/assert; no `assert response is not None`-only tests.

## Verification
- `qakit verify` (gates twice: ruff, mypy, pytest), or `pytest -q`. Subset: `pytest -q -k home`.
