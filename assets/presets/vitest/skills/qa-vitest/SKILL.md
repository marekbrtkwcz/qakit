---
name: qa-vitest
description: Enforce Vitest unit, integration, and component testing standards — deterministic isolation, automatic mock/timer cleanup, boundary coverage, and Biome linting.
---

# Vitest Unit & Integration Testing Standards (Constraints Only)

## Architecture
- **Deterministic Isolation:** Configure `restoreMocks: true`, `clearMocks: true`, and `unstubGlobals: true` in `vitest.config.ts`; never rely on test execution order or shared mutable module state.
- **Boundary & Table-Driven Coverage:** Use `test.each` / `describe.each` for domain rules, edge cases, and invalid inputs rather than copy-pasting nearly identical test bodies.
- **Controlled Time & External I/O:** Use `vi.useFakeTimers()` with `vi.useRealTimers()` in `afterEach` (and pin timezone/locale) for date/time-dependent logic. Mock only at real external boundaries (network, clock, storage, third-party services) — never mock internal collaborators you own, and pin stub response shapes against real contracts.
- **Explicit Coverage Thresholds:** Track meaningful branch and business-logic coverage; do not write assertion-free tests just to inflate line counts.

## Non-Negotiable Bans
- **No Arbitrary Sleeps:** Never use real `setTimeout` delays to wait for async state; await explicit promises, signals, or fake timer advancement (`vi.advanceTimersByTimeAsync`).
- **No Leaked Focus or Skips:** Never commit `test.only`, `describe.only`, or unexplained `test.skip` blocks.
- **No Blind Snapshots:** Avoid large `toMatchSnapshot()` dumps for complex objects or markup where targeted assertions communicate intent better.
- **Lint & Green Twice:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs.
