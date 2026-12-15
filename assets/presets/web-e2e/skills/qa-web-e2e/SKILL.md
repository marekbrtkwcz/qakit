---
name: qa-web-e2e
description: Enforce Playwright E2E standards — 3-layer API architecture, Page Objects, Zod schema validation, storageState auth reuse, console/5xx guards, Biome linting, and anti-flakiness bans.
---

# Web E2E Standards (Playwright — Constraints Only)

## Architecture
- **3-Layer API Separation:** Keep HTTP transport (`src/api/httpClient.ts`), domain API calls, and Zod response contracts (`src/schemas/`) decoupled from `tests/`.
- **Page Objects (`src/pages/`) vs Components (`src/components/`):** Model full pages or views as Page Objects and reusable cross-page UI fragments (modals, navbars, toasts, tables) as Components; wire them via Playwright fixtures (`mergeTests`) and never put `expect()` assertions on business rules inside low-level locator getters.
- **Tagging & DOM Inspection:** Tag `test.describe` blocks (e.g., `{ tag: ["@e2e", "@<feature>"] }`) for selective test execution, and when Playwright MCP (`browser_snapshot`) is available, inspect the live DOM before writing locators rather than guessing selectors.
- **Auth State Reuse (`storageState`):** Authenticate once via API in `tests/auth.setup.ts` and reuse `.auth/user.json` across specs — never repeat UI login in every test (reserve UI login strictly for dedicated login tests).
- **Zero Console & 5xx Background Noise:** Import `test` from `src/fixtures/test.ts` so uncaught `pageerror` exceptions and unexpected HTTP `5xx` responses fail the test automatically.
- **UI + API Verification:** For state-mutating flows (create/update/delete), assert both the visible UI outcome and the persisted API state.
- **Contract Validation:** Validate API payloads used for setup or verification against Zod schemas (`schema.parse(...)`).
- **Failure Diagnostics & Linting:** Keep `trace: "retain-on-failure"`, `screenshot: "only-on-failure"`, and `video: "retain-on-failure"` in `playwright.config.ts`, prefer WebP for CI screenshots and concise reporters (`failures-only` / `list` + JUnit) so agent/CI logs stay focused, scrub PII/auth tokens from recorded HARs and trace artifacts, and pass `npm run lint` (Biome) + `npm run typecheck`.
- **Aria Snapshots & WebAuthn (`Playwright 1.61–1.66`):** Prefer `toMatchAriaSnapshot(...)` over pixel diffs for UI structure; use virtual WebAuthn authenticators for passkeys, `AbortSignal` for cancelling long operations, and exclusive test locks (`v1.65`) instead of disabling `fullyParallel`.
- **Mixed / Legacy UI & Browser-Side JS:** Start with native Playwright locators (`getByRole`, `getByLabel`, `getByTestId`, `frameLocator`), but remember apps can mix frameworks (e.g., React with ExtJS/WebForms/Vaadin, Canvas, iframes, virtualized grids). When native primitives fall short, check the framework's docs and live DOM, then encapsulate minimal browser-side JS (`page.waitForFunction`, `locator.evaluate`, `page.evaluate`) in `src/components/` — never scatter raw `evaluate(...)` or auto-generated IDs in `tests/`, and note the boundary in `AGENTS.md`.

## Non-Negotiable Bans
- **Zero `waitForTimeout` & Zero Silent Retries:** Never use arbitrary sleeps (`page.waitForTimeout`, `setTimeout`) and keep `retries: 0` in `playwright.config.ts` and `test.describe.configure`. Error-condition retry arrays (`v1.66`) or `retryStrategy: "deferred" | "isolated"` require an explicit `qakit-waiver` for a documented infrastructure fault — never to mask flaky tests. Use web-first assertions (`expect(locator).toBeVisible()`) or explicit network/state waits.
- **No Unstubbed 3rd-Party Calls:** Never let tests call external 3rd-party APIs (payments, analytics, maps, email) live — intercept them deterministically with `page.route(...)` or recorded HARs.
- **Lifecycle Cleanup Only:** Use Playwright fixtures or `test.afterEach` for teardown — never ad-hoc `try/finally` inside test bodies.
- **Resilient Locators:** Prefer `getByRole`, `getByLabel`, `getByTestId`; forbid brittle CSS chains and XPath.
- **Test Isolation & Deterministic Data:** Every test must create its own data and pass in any execution order, including `--repeat-each=2 --fail-on-flaky-tests`. Store `@faker-js/faker` values in variables before invoking actions or `expect(...)` (never regenerate inline), forbid branching/loops (`if`/`switch`/`while`) inside a single `test(...)` body (use data arrays for parameterized cases), and avoid vague `toBeTruthy()` matchers.
