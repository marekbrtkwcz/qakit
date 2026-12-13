---
name: qa-quality-gates
description: Enforce deterministic QA quality gates, fix retry limits, Approval Gate, and local AGENTS.md precedence on every test change.
---

# QA Quality Gates (Constraints Only)

## Precedence
1. Local `AGENTS.md` in this repository ALWAYS overrides global rules and skills.
2. Check `AGENTS.md` for project test commands, lint commands, auth setup, and legacy exceptions before writing code.

## Non-Negotiable Gates
- **Linter / Static Checks:** Run the project's configured linter and typecheck before declaring work done. Never silence lint rules without explicit approval.
- **Green Twice in a Row:** Every new or modified test MUST pass **2 consecutive runs** without edits in between (e.g., `--repeat-each=2`, `-count=2`, or two sequential runs) to catch flakiness immediately. Never close a task on `qakit verify --rounds 1` (single-round runs are for local debugging only). When `qakit verify` / `qakit_verify` reports `flakyGates`, the gate passed in one round and failed in the other: stabilize the test (waits, ordering, shared state, randomness) — never change product logic to make it pass.
- **Max 3 Fix Attempts:** If a failing test or lint error is not resolved after 3 targeted fix attempts, STOP, report the exact failure output and root-cause hypothesis, and ask for direction. Never loop indefinitely.
- **Approval Gate (Review):** During code review, report findings first and wait for explicit approval before modifying files.
- **Cleanup Hygiene:** Prefer framework lifecycle hooks (`afterEach`, `t.Cleanup`, fixtures) over ad-hoc `try/finally` blocks for test teardown.
- **No Secret Leakage:** Never log raw tokens, cookies, or credentials in test output or assertions.
- **No Silent Skips or Expired Waivers:** Never leave undocumented skips (`test.skip`, `t.Skip`, `@pytest.mark.skip`, `continue-on-error: true`) or lint/type suppressions (`//nolint`, `eslint-disable`, `@ts-expect-error`, `# noqa`). Any temporary exception requires an adjacent `qakit-waiver: owner=@name expires=YYYY-MM-DD reason="..."` verified by `qakit audit`. A test that must stay skipped until configuration exists (live probe, external provider) takes `qakit-optin: env=VAR_NAME reason="..."` instead, and only if the skip really depends on `VAR_NAME` read in that file; never use it to park a failing or flaky test. Never add entries to `.qakit.audit-baseline.json` (or re-run `--write-baseline`) or hide new skips under `audit.exclude` in `.qakit.json` to silence a finding you introduced: the baseline only records pre-existing debt and should shrink via `qakit audit --prune-baseline`.
- **Evidence-Only Reporting:** Never claim tests, linters, or fixes passed without actually running them; never invent file paths, omit denominators from percentages, or claim codebase-wide absence from a single narrow grep.
- **Target Acceptance vs. Local Checks:** Report local verification (`qakit verify` / `qakit audit`) separately from target-environment acceptance (`Target: VERIFIED | FAILED | NOT PERFORMED | NOT APPLICABLE` with environment/evidence). Passing local checks or mocks never proves staging/production acceptance; never access external environments without explicit authorization.
