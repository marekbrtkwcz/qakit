# AGENTS.md (Project Overlay — Java JUnit 5 + REST Assured)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **API Client (`src/test/java/.../support/`):** REST Assured `RequestSpecification` builders with base URI, auth headers, and timeouts — never inline `given()` chains scattered across tests.
- **Test Suite (`src/test/java/`):** JUnit 5 (`@Test`, `@ParameterizedTest`) contract and regression tests; deterministic by default (in-process stub server), live-environment probes gated behind env vars.

## 2. Verification Commands (Quality Gates)
- **Build + tests (single run):** `mvn -q -B test`
- **Full verify (green twice in a row):** `qakit verify` (runs `mvn -q -B verify` twice). Gradle alternative: `./gradlew test` / `./gradlew check`.
- **Single test class:** `mvn -q -B test -Dtest=HealthApiTest`

## 3. Environment & Auth Notes
- Java 17+ and Maven 3.9+ (or the Gradle wrapper). Never commit real credentials: pass `BASE_URL` and `API_TOKEN` via environment variables and read them with `System.getenv`.
- Live-environment probes must check an allowlist before running (same pattern as the `security-reg` module's `QAKIT_SEC_ALLOWLIST`).

## 4. Architecture Conventions
- Keep REST Assured specifications in `support/` builders; tests contain only arrange-act-assert.
- Prefer an in-process stub (`com.sun.net.httpserver.HttpServer` on an ephemeral port) for deterministic tests — zero external network dependencies.
- Use `@ParameterizedTest` with `@MethodSource` for boundary/negative cases instead of copy-pasted test methods; register `t.Cleanup`-style teardown with `@AfterEach`.
- Assert both status code and decoded JSON body (Jackson `ObjectMapper` with `FAIL_ON_UNKNOWN_PROPERTIES`), never just `statusCode(200)`.

## 5. Known Legacy Exceptions
- *(List legacy endpoints or approved contract deviations here.)*
