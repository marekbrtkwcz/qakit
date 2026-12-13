---
name: qa-python-pytest
description: Engineering standards and anti-flakiness rules for Python pytest, Ruff, mypy (strict), httpx (sync and async), and coverage, run through the project's uv, Poetry, or venv environment.
---

# QA Python (`pytest` + `ruff` + `mypy` + `httpx`)

## Environment

- Run tools where the project installed them, in the order `qakit verify` uses: `uv.lock` → `uv run --frozen --all-extras <tool>`, `poetry.lock` → `poetry run <tool>`, else `.venv/bin/python -m <tool>`. Never `pip install` into the system interpreter and never edit `uv.lock`/`poetry.lock` by hand.

## Hard Rules

1. **Strict Typing & Linting:** Every file in `src/` and `tests/` passes `ruff check .` and `mypy src tests` (strict). No blanket `# type: ignore`, `# noqa`, `# pyright: ignore`, `# pylint: disable`, file-level `# ruff: noqa`, or `# mypy: ignore-errors`; a narrow code (`# type: ignore[attr-defined]`) needs a `qakit-waiver:` comment.
2. **No Silent Skips:** `pytest.skip`, `skipif`, `xfail`, `importorskip`, `unittest.skip`, and `expectedFailure` hide failures and fail `qakit audit` unless waived (`qakit-waiver: owner=@x expires=YYYY-MM-DD reason="..."`). `xfail_strict = true` is on: an xfail that passes fails the run.
3. **Explicit HTTP Timeouts:** Set `timeout=` on every `httpx.Client` / `httpx.AsyncClient`.
4. **Offline-First Contract Tests:** Use `httpx.MockTransport` (or `httpx.ASGITransport` for ASGI apps) through the `make_client` fixture and the `route(...)` helper in `tests/http_mocks.py`. Live-network tests are opt-in via an environment variable with an adjacent `qakit-optin: env=VAR_NAME reason="..."` comment next to the skip guard (where `VAR_NAME` is read in that file) and kept out of the default run.
5. **Async Tests:** Mark them `pytest.mark.anyio` (the anyio plugin ships with httpx; `anyio_backend` pins asyncio). Use `async with httpx.AsyncClient(...)`; never call `asyncio.run` inside a test or mix event loops.
6. **Fixtures & Isolation:** Use `tmp_path`, `monkeypatch`, and `yield` fixtures for state and cleanup; keep shared fixtures in `tests/conftest.py` and plain helpers in importable modules (never `from conftest import ...`). Default to function scope; widen to `module`/`session` only for immutable, expensive setup. No reliance on test order, global singletons, or `time.sleep`.
7. **Parametrized Boundaries:** Use `@pytest.mark.parametrize` with explicit `ids=` for boundary, validation, and negative cases (`NB-*`). For input-space invariants, prefer `hypothesis` property tests with `@settings(derandomize=True)` or a recorded database so CI is deterministic.
8. **Coverage:** `pytest` runs with `--cov=src --cov-branch` and `fail_under = 85`. Add tests instead of lowering the threshold or adding `# pragma: no cover` to reachable code. Pass `--no-cov` only for local subsets (`pytest -k name --no-cov`).
9. **Green Twice in a Row:** Every new or modified test passes twice in a row (`qakit verify`, or the pytest command above run twice).
10. **Secret Hygiene:** Never log raw `Authorization` headers, cookies, or API tokens in assertions, fixtures, or failure messages.
