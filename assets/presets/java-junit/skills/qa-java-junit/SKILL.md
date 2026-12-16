---
name: qa-java-junit
description: Engineering standards for Java QA suites — JUnit 5 (Maven or Gradle) with REST Assured contract tests, deterministic in-process stubs, Jackson strict decoding, and green-twice verification via mvn/gradlew.
---

# QA Java (JUnit 5 + REST Assured + Maven/Gradle)

## Environment
- Java 17+; build with Maven (`mvn -q -B test`) or Gradle (`./gradlew test`). `qakit verify` runs the preset gates twice in a row — both runs must be green, not cached.
- Never commit credentials: `BASE_URL` / `API_TOKEN` come from environment variables only.

## Hard Rules
- **Deterministic by default:** use an in-process stub (`com.sun.net.httpserver.HttpServer` on an ephemeral port) or WireMock instead of live endpoints. A test that needs a live environment is gated on an env var and allowlisted.
- **Assert the contract, not just the status:** decode the JSON body with Jackson (`FAIL_ON_UNKNOWN_PROPERTIES`) and assert concrete fields — `statusCode(200)` alone is a weak assertion.
- **One spec builder per API:** REST Assured `RequestSpecification` with base URI/auth/timeout lives in a `support/` class; tests stay arrange-act-assert.
- **Boundaries via `@ParameterizedTest` + `@MethodSource`** — never copy-paste test methods for each edge case.
- **Cleanup in `@AfterEach`/`@AfterAll`** (stop servers, close clients); never leak threads or ports between tests.

## Anti-Flakiness Bans
- No `Thread.sleep(...)` — await readiness by polling the stub/endpoint with a deadline, or use Awaitility.
- No `catch (Exception e) {}` swallowing — assert the expected exception with `assertThrows(...)` or fail the test.
- No tests without assertions; no assertions that are only `assertNotNull(...)` / `assertTrue(x != null)`.

## Verification
- `qakit verify` (runs the gates twice), or `mvn -q -B verify` / `./gradlew check` directly. A single class: `mvn -q -B test -Dtest=HealthApiTest`.
