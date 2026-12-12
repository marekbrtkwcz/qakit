---
name: qa-python-pytest
description: Engineering standards and anti-flakiness rules for Python pytest, Ruff, mypy (strict), and httpx API/contract test suites.
---

# QA Python (`pytest` + `ruff` + `mypy` + `httpx`)

## Hard Rules
1. **Strict Typing & Linting:** Every test and helper in `src/` and `tests/` must pass `ruff check .` and `mypy src tests` (strict mode). Never suppress errors with blanket `# type: ignore` or `# noqa` without an inline justification.
2. **Explicit HTTP Timeouts:** Always configure an explicit `timeout=` on `httpx.Client` / `httpx.AsyncClient`. Never rely on unbounded waits.
3. **Deterministic Isolation:** Use `tmp_path`, `monkeypatch`, and `yield`-based `pytest` fixtures for all state and cleanup. Never rely on test execution order, global mutable singletons, or wall-clock `time.sleep(...)`.
4. **Offline-First Contract Tests:** Use `httpx.MockTransport` (or `httpx.ASGITransport` for ASGI apps) for deterministic unit/contract suites; gate live-network tests behind an explicit environment variable (e.g. `API_BASE_URL`) and mark them clearly.
5. **Parametrized Boundaries:** Use `@pytest.mark.parametrize` with explicit `ids=` for boundary, validation, and negative cases (`NB-*`).
6. **Green Twice in a Row:** Every new or modified test must pass twice in a row (`pytest -q && pytest -q` or `qakit verify`) before finishing.
7. **Secret Hygiene:** Never log raw `Authorization` headers, cookies, or API tokens in failure messages or fixtures.
