# AGENTS.md (Project Overlay — Python pytest)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **Target API / Client (`src/`):** Typed Python modules and `httpx` client wrappers with explicit timeouts and contract validation.
- **Test Suite (`tests/`):** Deterministic `pytest` unit and HTTP contract tests using `httpx.MockTransport` or isolated fixtures (`tmp_path`, `monkeypatch`).

## 2. Verification Commands (Quality Gates)
Run tools through the project's environment: `uv run --frozen --all-extras <tool>` when `uv.lock` exists, `poetry run <tool>` with `poetry.lock`, otherwise `.venv/bin/python -m <tool>` (`qakit verify` picks the same runner).
- **Lint:** `ruff check .`
- **Typecheck:** `mypy src tests`
- **Tests (single run, with coverage):** `pytest -q`
- **Tests (green twice in a row):** `qakit verify` (or `pytest -q && pytest -q`)
- **Local subset without the coverage threshold:** `pytest -q -k <name> --no-cov`

## 3. Environment & Auth Notes
- Use Python 3.11+ inside a virtual environment: `uv sync --all-extras`, `poetry install --all-extras`, or `python -m venv .venv && .venv/bin/pip install -e ".[dev]"`.
- Never commit `.venv/`, `__pycache__/`, `.coverage`, `.env`, or real credentials; commit `uv.lock` / `poetry.lock` when you use one.
- Pass base URLs and tokens via environment variables (`API_BASE_URL`, `API_TOKEN`) and never log raw secrets.

## 4. Architecture Conventions
- Keep HTTP contract assertions separated from raw transport calls (`src/api_client.py` vs `tests/`).
- Use `@pytest.mark.parametrize` for boundary and negative cases instead of copy-pasting test functions.
- Use `pytest` fixtures (`tmp_path`, `monkeypatch`, `yield` teardown) for cleanup — never leave files or mutated env vars behind.
- Shared fixtures live in `tests/conftest.py` (`make_client`, `anyio_backend`); importable helpers live in `tests/http_mocks.py` (`route`, `json_response`).
- Async tests use `pytestmark = pytest.mark.anyio` with `httpx.AsyncClient` over `httpx.MockTransport`.

## 5. Known Legacy Exceptions
- *(List any legacy endpoints, temporary skips, or known flake workarounds here.)*
