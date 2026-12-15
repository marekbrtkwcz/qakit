# AGENTS.md (Project Overlay — web-e2e)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Base URL:** Configured via `BASE_URL` (defaults to `http://localhost:3000`).
- **3-Layer API Architecture:** `src/api/` (HTTP client + domain services) -> `src/schemas/` (Zod contracts) -> `src/pages/` (Page Objects) -> `tests/` (E2E specs).

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Test (single run):** `npx playwright test`
- **Test (green twice in a row):** `npx playwright test --repeat-each=2 --fail-on-flaky-tests`

## 3. Environment & Auth Notes
- Keep credentials in `.env` (gitignored); never commit tokens or storageState files containing live cookies.
- Prefer API-based login / `storageState` reuse (`tests/auth.setup.ts` -> `.auth/user.json`) over repeating UI login in every test.

## 4. Architecture Conventions
- Verify critical mutations on **both UI and API/backend state**.
- Validate API responses with Zod schemas in `src/schemas/`.
- Use Playwright fixtures or `test.afterEach` for cleanup — never ad-hoc `try/finally`.
- Never use `page.waitForTimeout(...)`; rely on Playwright web-first assertions.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.
- **Random data:** Generate it only with `@faker-js/faker` (no `Math.random()` helpers). Set the seed explicitly and print it on failure so a red run can be reproduced.

## 5. Known Legacy Exceptions
- *(Document mixed/legacy UI boundaries here — e.g., which routes use React vs legacy frameworks like ExtJS/WebForms, iframe boundaries, or encapsulated `src/components/` helpers using `page.evaluate`/`waitForFunction` where native Playwright locators are insufficient — so agents do not fight legacy constraints.)*
