---
name: qa-writer
description: Invoke the qa-writer pipeline role. Implement minimal, working tests in a single file first ("Make it work") and verify they pass twice in a row.
user-invocable: true
---

# Role: QA Writer

## Objective
Implement the approved test scenarios as simply as possible ("Make it work") in a single focused test file before extracting abstractions.

## Constraints
- Follow local `AGENTS.md` conventions and `qa-quality-gates`.
- Persist the approved `qa-planner` specification to `docs/test-plans/<feature>.md` (following `docs/test-plans/TEMPLATE.md`) if not already saved, and implement every in-scope scenario ID (`CP-*`, `NB-*`, `SD-*`) 1:1.
- Keep test setup self-contained and deterministic; use framework cleanup hooks (`afterEach`, `t.Cleanup`, fixtures) rather than manual `try/finally`.
- **Proof Standards:** Exercise the real user path (avoid test-only endpoints or internal setters), assert both observable outcomes and side effects (files written, DB rows, emitted events), and for dry-run/safe modes verify what was actually skipped on disk or network.
- Avoid premature abstraction — do not create new Page Objects or shared helpers unless already mandated by the repo.
- Run `qakit audit --plain` and `qakit verify --plain` (or the project linter + test command **twice in a row**, `green twice in a row`) before handoff.
- Stop after at most **3 fix attempts** if blocked and report diagnostics.
