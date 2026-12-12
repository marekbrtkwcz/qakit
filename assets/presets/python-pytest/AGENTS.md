# AGENTS.md (Project Overlay — Python pytest)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **Target API / Client (`src/`):** Typed Python modules and `httpx` client wrappers with explicit timeouts and contract validation.
- **Test Suite (`tests/`):** Deterministic `pytest` unit and HTTP contract tests using `httpx.MockTransport` or isolated fixtures (`tmp_path`, `monkeypatch`).

## 2. Verification Commands (Quality Gates)
- **Lint:** `ruff check .`
- **Typecheck:** `mypy src tests`
- **Tests (single run):** `pytest -q`
- **Tests (green twice in a row):** `pytest -q && pytest -q`

## 3. Environment & Auth Notes
- Use Python 3.11+ inside a virtual environment (`.venv`).
- Never commit `.venv/`, `__pycache__/`, `.env`, or real credentials.
- Pass base URLs and tokens via environment variables (`API_BASE_URL`, `API_TOKEN`) and never log raw secrets.

## 4. Architecture Conventions
- Keep HTTP contract assertions separated from raw transport calls (`src/api_client.py` vs `tests/`).
- Use `@pytest.mark.parametrize` for boundary and negative cases instead of copy-pasting test functions.
- Use `pytest` fixtures (`tmp_path`, `monkeypatch`, `yield` teardown) for cleanup — never leave files or mutated env vars behind.

## 5. Known Legacy Exceptions
- *(List any legacy endpoints, temporary skips, or known flake workarounds here.)*
