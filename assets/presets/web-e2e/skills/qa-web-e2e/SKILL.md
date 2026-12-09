---
name: qa-web-e2e
description: Enforce Playwright E2E standards — 3-layer API architecture, Page Objects, Zod schema validation, UI+API state checks, and anti-flakiness bans.
---

# Web E2E Standards (Playwright — Constraints Only)

## Architecture
- **3-Layer API Separation:** Keep HTTP transport (`src/api/httpClient.ts`), domain API calls, and Zod response contracts (`src/schemas/`) decoupled from `tests/`.
- **Page Objects (`src/pages/`):** Encapsulate locators and user flows; never put `expect()` assertions on business rules inside low-level locator getters.
- **UI + API Verification:** For state-mutating flows (create/update/delete), assert both the visible UI outcome and the persisted API state.
- **Contract Validation:** Validate API payloads used for setup or verification against Zod schemas (`schema.parse(...)`).

## Non-Negotiable Bans
- **Zero `waitForTimeout`:** Never use arbitrary sleeps (`page.waitForTimeout`, `setTimeout`). Use web-first assertions (`expect(locator).toBeVisible()`) or explicit network/state waits.
- **Lifecycle Cleanup Only:** Use Playwright fixtures or `test.afterEach` for teardown — never ad-hoc `try/finally` inside test bodies.
- **Resilient Locators:** Prefer `getByRole`, `getByLabel`, `getByTestId`; forbid brittle CSS chains and XPath.
- **Test Isolation:** Every test must create its own data and pass in any execution order, including `--repeat-each=2`.
