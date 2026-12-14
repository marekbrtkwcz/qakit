# AGENTS.md (Project Overlay — mobile-e2e)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **SUT:** The mobile app under test, configured via `APP_PATH` (installable file) or `APP_PACKAGE`/`APP_ACTIVITY` (Android, already installed) / `BUNDLE_ID` (iOS, already installed).
- **Device farm:** An Appium server at `APPIUM_HOST:APPIUM_PORT` (default `127.0.0.1:4723`) with a device/emulator named `DEVICE_NAME`.
- **Flow:** A Maestro YAML file in `flows/` (UI smoke flows that run without code).
- **Spec:** A WebdriverIO + Appium Mocha spec in `tests/mobile/` (full control: gestures, API setup, deep links).

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Unit tests (device-free, CI-safe):** `npm test`
- **Smoke check (allowed for AI agents, no device needed):** `npm run smoke` (unit tests + `maestro test --dry-run flows/`)
- **Device tests (needs a device/emulator + Appium):** `npm run test:mobile` (WebdriverIO/Appium), `npm run maestro` (Maestro flows)
- **Green twice in a row:** Run `npm run smoke` twice consecutively; device tests with `--repeat-each`-style retries only in CI (`wdio.conf.ts` sets `retries: 1` when `CI=true`).

## 3. Environment & Auth Notes
- **HARD SAFETY RULE:** AI agents may ONLY run `npm test` and `npm run smoke`. Never run `npm run test:mobile` or `npm run maestro` from an agent session — they need a real device/emulator and an Appium server. CI runs device tests only when the `MOBILE_DEVICE` repository variable is set.
- Never log auth tokens, session ids, or credentials in test output; Maestro/Wdio artifacts (screenshots, videos, logs) must not contain PII — scrub before committing.
- All device/app configuration comes from `.env` (`APPIUM_*`, `PLATFORM_*`, `DEVICE_NAME`, `APP_*`, `BUNDLE_ID`); never hardcode device names or app paths in specs.

## 4. Architecture Conventions
- **Screen Objects (`src/screens/`):** Model screens as classes with locators by accessibility id (`~id`) or test tag; never put assertions inside locator getters, never use XPath or index-based selectors.
- **Two complementary layers:** Maestro YAML flows in `flows/` for UI smoke; WebdriverIO specs in `tests/mobile/` for anything needing API setup, gestures, or deep links. Do not duplicate the same flow in both.
- **No fixed sleeps:** Use `waitForDisplayed`/`waitForExist` with explicit timeouts — never `driver.pause(...)` or `setTimeout` in specs.
- **Deterministic data:** Create per-test data via the backend API (`BASE_URL`) or `@faker-js/faker` captured in variables before acting; tests must pass in any order and under `retries: 1`.
- **Test isolation:** Every spec resets app state (`appium:noReset: false`, terminate/relaunch in `beforeEach` when needed) — never depend on another spec's leftovers.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
