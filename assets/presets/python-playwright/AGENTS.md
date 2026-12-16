# AGENTS.md (Project Overlay — Python + Playwright)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **Page Objects (`tests/pages/`):** Playwright Python page models with resilient locators (`get_by_role`, `get_by_test_id`) — never CSS `.nth(...)` or XPath; assertions never live inside locator getters.
- **Test Suite (`tests/`):** `pytest` + `pytest-playwright` E2E tests; deterministic by default via an in-process `http.server` stub page on an ephemeral port.

## 2. Verification Commands (Quality Gates)
Run tools through the project's environment (`uv run --frozen --all-extras <tool>` with `uv.lock`, `poetry run <tool>` with `poetry.lock`, else `.venv/bin/python -m <tool>` — `qakit verify` picks the same runner):
- **Lint:** `ruff check .`
- **Typecheck:** `mypy tests`
- **Tests (single run):** `pytest -q`
- **Tests (green twice in a row):** `qakit verify`
- **Playwright browsers:** install once per machine/CI agent: `playwright install chromium`.

## 3. Environment & Auth Notes
- Python 3.11+ in a virtual environment. Never commit `.venv/`, `.playwright/`, real credentials, or HAR/trace artifacts with tokens.
- Read `BASE_URL` / credentials from environment variables; live-environment tests must check an allowlisted origin first.

## 4. Architecture Conventions
- `pytest-playwright` provides the `page`/`context` fixtures; keep Playwright config in `playwright.config.py`-less ini options (`pyproject.toml`) or a `conftest.py` `pytest_configure` — headless in CI, `base_url` from env.
- Assert visible state with `expect(locator).to_have_text(...)` (web-first), never `page.wait_for_timeout(...)`.
- Use `tmp_path` / `yield` fixtures for cleanup; deterministic data builders instead of `random`.

## 5. Known Legacy Exceptions
- *(List legacy endpoints or approved deviations here.)*
