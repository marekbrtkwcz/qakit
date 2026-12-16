# AGENTS.md (Project Overlay — Java Playwright E2E)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **Page Objects (`src/test/java/.../pages/`):** Encapsulate resilient Playwright locators (`getByRole`, `getByLabel`, `getByTestId`) and user actions — never raw XPath or CSS chains in tests.
- **Test Suite (`src/test/java/`):** JUnit 5 + Playwright Java E2E tests; deterministic by default via an in-process `HttpServer` stub, with live-environment runs gated behind `BASE_URL`.

## 2. Verification Commands (Quality Gates)
- **Install Chromium once:** `mvn -q exec:java -e -Dexec.mainClass=com.microsoft.playwright.CLI -Dexec.args="install chromium"`
- **Build + tests (single run):** `mvn -q -B test`
- **Full verify (green twice in a row):** `qakit verify` (runs `mvn -q -B verify` twice). Gradle alternative: `./gradlew test` / `./gradlew check`.
- **Single test class:** `mvn -q -B test -Dtest=HomePageTest`

## 3. Environment & Auth Notes
- Java 17+ and Maven 3.9+ (or the Gradle wrapper). Never commit real credentials: pass `BASE_URL` and auth tokens via environment variables (`System.getenv`).
- Live-environment probes must check an allowlist before navigating outside loopback.

## 4. Architecture Conventions
- Share one `Playwright` + `Browser` instance per test class (`@BeforeAll` / `@AfterAll`), and isolate every test in its own `BrowserContext` + `Page` (`@BeforeEach` / `@AfterEach`).
- Keep locators in `pages/`; use web-first `PlaywrightAssertions.assertThat(...)` instead of `Thread.sleep(...)` or `page.waitForTimeout(...)`.
- Prefer an in-process stub (`com.sun.net.httpserver.HttpServer` on port `0`) for deterministic tests with zero external network calls.

## 5. Known Legacy Exceptions
- *(List legacy UI pages or approved deviations here.)*
