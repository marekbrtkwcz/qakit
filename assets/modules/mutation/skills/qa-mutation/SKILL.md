---
name: qa-mutation
description: Run and interpret mutation testing (Stryker for JS/TS, mutmut for Python, gremlins or go-mutesting for Go) to prove assertions kill real defects rather than merely executing lines.
---

# Mutation Testing Skill (`qa-mutation`)

Use this skill during `qa-review` or after `qa-writer` finishes a high-risk feature to verify that green tests actually **detect regressions** (kill mutants) rather than only executing code paths.

## 1. When to Run Mutation Testing
- After writing or refactoring tests for critical business rules, parsers, auth/permissions, billing, or state machines.
- Whenever line coverage is high (>85%) yet bugs still slip through — a sign of weak or missing assertions.
- Scope runs to changed files first (`--mutate`, `--paths-to-mutate`, or target package) so feedback stays under 2 minutes.

## 2. Stack Commands
- **JS / TS (Vitest / Jest / Playwright):**
  - `npx stryker run` (configured via `stryker.config.json`).
  - Narrow scope to changed files: `npx stryker run -m "src/orders/**/*.ts"`.
- **Python (`pytest`):**
  - `mutmut run` (configured via `pyproject.toml` / `mutmut_config.py`), then `mutmut results` and `mutmut show <id>`.
- **Go (`go test`):**
  - `gremlins unleash ./...` (configured via `.gremlins.yml`) or `go-mutesting ./internal/...`.

## 3. Interpreting Results
- **Killed:** A test failed when the code was mutated — good.
- **Survived:** All tests still passed despite a behavior change — investigate! Either:
  1. **Missing assertion / edge case** (most common): add a targeted test that asserts the mutated behavior (boundary value, negation, error return, off-by-one).
  2. **Dead code:** remove the unreachable branch instead of testing it.
  3. **Equivalent mutant:** the mutation cannot change observable behavior; document briefly and do not write tautological tests just to chase 100%.
- **No Coverage:** Code wasn't executed by any test at all — hand off to `qa-test-gap` / `qa-writer`.
- **Timeout:** Usually an infinite loop caused by a loop-condition mutant (counts as detected, not a survivor).

## 4. Non-Negotiable Rules
1. **Never lower mutation thresholds** (`thresholds.break` in `stryker.config.json`, `threshold-efficacy` in `.gremlins.yml`) to make a red run pass.
2. **Never disable mutators globally** to silence surviving mutants; fix the test assertions instead.
3. **Never add tautology assertions** (`expect(true).toBe(true)`, `assert True`) — `qakit audit` flags them and they kill zero mutants.
4. **Optional `verify.gates` integration:** For critical packages, teams may wire a scoped mutation command into `.qakit.json` under `verify.gates` (run with `qakit verify --gate mutation --rounds 1` since mutation runs are deterministic and heavier than unit tests).
