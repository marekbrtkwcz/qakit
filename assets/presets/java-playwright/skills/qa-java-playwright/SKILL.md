---
name: qa-java-playwright
description: Engineering standards for Java Web E2E suites — JUnit 5 + Playwright Java (Maven or Gradle) with Page Objects, BrowserContext isolation, web-first PlaywrightAssertions, deterministic in-process stubs, and green-twice verification.
---

# QA Java Playwright (JUnit 5 + Playwright Java)

## Environment
- Java 17+; build with Maven (`mvn -q -B test`) or Gradle (`./gradlew test`). `qakit verify` runs `mvn -q -B verify` twice in a row — both runs must be green.
- Install the matching Chromium binary via the Java Playwright CLI (never `npx`, which may fetch a mismatched version):
  `mvn -q exec:java -e -Dexec.mainClass=com.microsoft.playwright.CLI -Dexec.args="install chromium"`
- Never commit credentials: `BASE_URL` and auth tokens come from environment variables (`System.getenv`).

## Hard Rules
- **Deterministic by default:** serve stub pages from an in-process `com.sun.net.httpserver.HttpServer` on `127.0.0.1:0`. Live-environment tests are gated on `BASE_URL` and an allowlisted origin.
- **Browser lifecycle & isolation:** create `Playwright` + `Browser` in `@BeforeAll` and close them in `@AfterAll`; create a fresh `BrowserContext` + `Page` per test in `@BeforeEach` / `@AfterEach` so cookies and storage never leak.
- **Page Objects in `pages/`:** use resilient locators (`getByRole`, `getByLabel`, `getByTestId`) — never XPath (`//...`) or brittle `.nth(...)` chains. Keep assertions in tests, not inside locator getters.
- **Web-first assertions only:** use `PlaywrightAssertions.assertThat(locator).hasText(...)` / `assertThat(page).hasTitle(...)` instead of manual polling or `isVisible()` snapshots.

## Anti-Flakiness Bans
- No `Thread.sleep(...)` or `page.waitForTimeout(...)` — rely on web-first `assertThat(...)` auto-waiting.
- No empty `catch (Exception e) {}` or `@Disabled` without a valid `qakit-waiver`.
- No `@Test` without assertions, and no weak-only assertions (`assertNotNull` alone).

## Verification
- `qakit verify` (green twice), or `mvn -q -B verify` / `./gradlew check`. Single class: `mvn -q -B test -Dtest=HomePageTest`.
