---
name: qa-mobile-e2e
description: Enforce mobile E2E standards for Appium/WebdriverIO specs and Maestro flows — accessibility-id locators, Screen Objects, no fixed sleeps, deterministic data, device-free CI smoke, and Biome linting.
---

# Mobile E2E Standards (Appium / WebdriverIO / Maestro — Constraints Only)

## Architecture
- **Screen Objects (`src/screens/`):** Model each screen as a class; locators use accessibility ids (`~id`) or test tags — never XPath, never index-based selectors. Assertions never live inside locator getters.
- **Two layers, no duplication:** Maestro YAML flows in `flows/` for UI smoke (`maestro test flows/`), WebdriverIO specs in `tests/mobile/` for flows needing API setup, gestures, or deep links (`wdio run wdio.conf.ts` via `npm run test:mobile`).
- **Device configuration via env only:** Appium server, platform, device, and app coordinates come from `config/env.ts` (`.env`) — never hardcode them in specs or flows.
- **Backend setup/verification over UI:** For state setup or verification, call the API at `BASE_URL` — do not drive the whole fixture through the UI.
- **Hybrid & cross-platform apps:** For React Native (`testID` vs `accessibilityLabel`), Flutter (Semantics/`semanticsLabel`), WebView context switching (`NATIVE_APP` ↔ `WEBVIEW`), deep links, and permission dialogs, consult `references/hybrid-and-cross-platform.md` before writing locators.

## Non-Negotiable Bans
- **Zero fixed sleeps:** Never use `driver.pause(...)`, `setTimeout`, or Maestro `sleep` as a synchronization mechanism. Use `waitForDisplayed`/`waitForExist` with explicit timeouts, or Maestro `assertVisible`/`extendedWaitUntil`.
- **No live 3rd-party calls:** Payments, analytics, maps, push providers — intercept or stub them deterministically; never hit them from a device test.
- **Resilient locators:** accessibility id / test tag first, `getByText`-style content second; brittle resource-id chains and XPath are forbidden.
- **Test isolation & deterministic data:** Every test creates its own data (API or seeded `@faker-js/faker` values stored in variables before acting) and passes in any order with retries disabled (`retries: 0`; a retry is a hidden flake — it needs a `qakit-waiver`); no branching inside a single test body — use data arrays.
- **Agent safety:** Agents run only `npm test` and `npm run smoke` (device-free). Device runs (`test:mobile`, `maestro`) are for humans/CI with a real device — never launch them from an agent session.
- **Hygiene & gates:** Scrub PII/tokens from screenshots, videos, and logs before committing; pass `npm run lint` (Biome) and `npm run typecheck`; CI gates on `npm run smoke` plus the qakit drift/audit job.
