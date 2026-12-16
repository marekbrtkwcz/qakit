---
name: qa-dotnet-playwright
description: Engineering standards for .NET QA suites — xUnit/NUnit with Playwright .NET (Chromium), deterministic in-process stub pages, strict System.Text.Json decoding, and green-twice verification via dotnet test.
---

# QA .NET (xUnit + Playwright .NET)

## Environment
- .NET 8+ SDK. Run `dotnet test`; `qakit verify` builds once and runs the tests twice — both runs must be green.
- Install the Playwright browser once per machine/CI agent: `dotnet tool install --global Microsoft.Playwright.CLI && playwright install chromium` (or `npx playwright install chromium`).

## Hard Rules
- **Deterministic by default:** serve stub pages from an in-process `HttpListener` on a free loopback port. Live-environment tests are gated on `BASE_URL` and an allowlisted origin.
- **Page Objects in `Pages/`:** resilient locators only (role, test-id, label) — never `.nth(...)` or XPath. Assertions never live inside locator getters.
- **Assert state, not presence:** `Expect(locator).ToHaveTextAsync("Welcome")` over `IsVisibleAsync()` alone; for mutating flows assert both UI and API state.
- **Strict JSON:** `JsonSerializerOptions` with unknown-member rejection; assert concrete fields, not just HTTP 200.
- **Disposal:** launch the browser in a class/collection fixture with `await using`; never leak browser processes between tests.

## Anti-Flakiness Bans
- No `Task.Delay(...)` — use `Expect(...).ToHave*Async(...)` web-first assertions with an explicit timeout.
- No empty `catch { }` — use `Assert.ThrowsAsync<T>(...)` for expected failures.
- No `[Fact]` without assertions; no assertions that are only `Assert.NotNull(x)`.

## Verification
- `qakit verify` (green twice), or `dotnet build && dotnet test`. Single test: `dotnet test --filter "FullyQualifiedName~HomePageTests"`.
