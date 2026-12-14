---
name: qa-test-data
description: Enforce stateless, isolated test data factories (Go builders, Python factory-boy/dataclasses, TS Fishery/builders, testcontainers cleanup) with zero shared mutable state between tests.
---

# QA Test Data Factories (Constraints Only)

## Non-Negotiable Rules
- **Zero Shared Mutable State:** Never share mutable fixture objects, hardcoded user emails, or static primary keys across tests. Every test builds its own fresh record via a factory function (`NewUser(...)`, `build_user(...)`, `buildUser(...)`).
- **Deterministic Uniqueness:** Generate unique identifiers (monotonic atomic counters, per-test `t.Name()`, or seeded sequences) so parallel runs (`go test -race`, `pytest -n auto`, Playwright workers) never collide on unique constraints.
- **Minimal Explicit Overrides:** Factories supply valid defaults for every required field; each test overrides ONLY the fields relevant to the scenario under test so test intent stays obvious.
- **No Wall-Clock Flakiness & Explicit Clock Control:** Pass explicit UTC timestamps or injectable clocks into factories instead of `time.Now()` / `Date.now()` / `datetime.now()`. Freeze or advance time deterministically using `page.clock.install()` / `page.clock.setFixedTime(...)` (Playwright), `vi.useFakeTimers()` / `vi.setSystemTime(...)` (Vitest), `freezegun` / `time-machine` (Python), or an injected `func() time.Time` (Go), and always restore real timers in teardown (`afterEach`, `yield`, `t.Cleanup`).
- **Parallel Worker Isolation (`--workers > 1`):** Scope tenants, schemas, storage keys, and user accounts per worker (`testInfo.parallelIndex` in Playwright, `PYTEST_XDIST_WORKER` in `pytest -n auto`, isolated `t.TempDir()` / schema prefix in Go). Never share login sessions, mutable carts, or global `TRUNCATE` calls across parallel workers.
- **Container & DB Cleanup Hygiene:** When using `testcontainers` or real databases, scope cleanup to framework hooks (`t.Cleanup`, `pytest` fixtures with `yield`, Playwright `afterEach`) and prefer per-test schemas/transactions over `TRUNCATE` races.
- **Never Embed Real PII or Secrets:** Use RFC 2606 domains (`@example.com`, `@example.test`) and clearly synthetic tokens (`test-token-...`) in all factories.
