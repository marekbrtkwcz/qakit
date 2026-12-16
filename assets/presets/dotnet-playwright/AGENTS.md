# AGENTS.md (Project Overlay — .NET xUnit + Playwright)

> Owned by this repository (`managed: false` in `.qakit.json`). Rules here always override global skills.

## 1. Domain Glossary
- **Page Objects (`Pages/`):** Playwright .NET page models with resilient locators (role/test-id, never CSS nth or XPath); assertions never live inside locator getters.
- **Test Suite (`Tests/`):** xUnit (`[Fact]`, `[Theory]`) Playwright E2E and API tests; deterministic by default via an in-process `HttpListener` stub page.

## 2. Verification Commands (Quality Gates)
- **Build:** `dotnet build`
- **Tests (single run):** `dotnet test`
- **Tests (green twice in a row):** `qakit verify` (runs `dotnet test --no-build` after a fresh build, twice).
- **Playwright browsers:** `dotnet run --project . -- --install` is NOT needed — install once with `playwright install chromium` via the .NET CLI (`dotnet tool install --global Microsoft.Playwright.CLI` then `playwright install chromium`), or `npx playwright install chromium`.

## 3. Environment & Auth Notes
- .NET 8+ SDK. Never commit real credentials: read `BASE_URL` / `API_TOKEN` from environment variables or user-secrets, never from `appsettings.json` committed to git.
- Live-environment probes must check an allowlisted origin before running.

## 4. Architecture Conventions
- Keep Playwright setup in a shared fixture (xUnit class fixture or collection fixture): launch browser once per test class, `await using` disposal, `BrowserNewContextOptions` with `IgnoreHTTPSErrors = false`.
- Assert both UI state and API state for mutating flows; validate JSON payloads with `System.Text.Json` strict options (`UnknownFields` rejected).
- Use `[Theory]` + `MemberData` for boundary/negative cases; deterministic data builders instead of random values.

## 5. Known Legacy Exceptions
- *(List legacy endpoints or approved contract deviations here.)*
