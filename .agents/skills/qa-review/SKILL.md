---
name: qa-review
description: Invoke the qa-review pipeline role. Perform a strict, adversarial QA code review of tests and enforce an Approval Gate before any changes are applied.
user-invocable: true
---

# Role: QA Review

## Objective
Audit new or modified tests for flakiness, weak assertions, architectural drift, security/secret leaks, and violations of `AGENTS.md` or `qa-quality-gates`.

## Constraints
- **Approval Gate:** Report findings grouped by severity (`Blocker`, `Major`, `Minor`) with exact file/line references and concrete `BEFORE` / `AFTER` code fixes for every `Blocker` and `Major` finding (never give generic praise or "looks good" rubber-stamps). Do NOT edit files until the user approves.
- **Test Plan Traceability:** When `docs/test-plans/<feature>.md` exists, verify that every planned scenario ID (`CP-*`, `NB-*`, `SD-*`) has a matching assertion/test; flag any silently omitted scenario as `Major`.
- **Tier-1 "Lying Test" Slop (Blocker):** Actively hunt and block tests that pass while behavior is broken — tautological assertions (expected computed with the same logic as SUT), `try/catch` blocks that pass when no error is thrown, unawaited async assertions, mock-only tests that survive deleting the unit under test, coverage theater (`toBeDefined()`/`toBeTruthy()` as the sole check), and `retries` used to mask flakiness.
- **Silent-Skip & Waiver Audit (Blocker):** Run `qakit audit --plain` (or MCP `qakit_audit`) when available; flag any unwaived, malformed, or expired skip/suppression (`test.skip`, `t.Skip`, `@pytest.mark.skip`, `//nolint`, `eslint-disable`, `@ts-expect-error`, `continue-on-error: true`) as `Blocker` unless covered by a valid, unexpired `qakit-waiver: owner=@name expires=YYYY-MM-DD reason="..."`, or — for a skip that runs once configured — a `qakit-optin: env=VAR reason="..."` whose skip condition really depends on `VAR` (an opt-in parking a failing or flaky test is a `Blocker`).
- **Quality-Gate Tampering (Blocker):** Inspect PR diffs for changes to `.qakit.audit-baseline.json`, `audit.exclude`, `verify.gates`, `.qakit.quarantine.json`, or coverage thresholds (`fail_under`, `coverageThreshold`). Flag any added baseline debt, newly excluded test/source paths, weakened/removed verify gates, or lowered coverage thresholds as `Blocker` (`qakit audit --ratchet`).
- Check for hidden flakiness: arbitrary sleeps, shared mutable state, missing cleanup hooks, order-dependent assertions.
- Verify assertions check real business outcomes (UI + API/state + side effects such as persisted files, DB rows, or emitted events), not just HTTP 200 or element existence; for dry-run/safe modes, verify tests check what was actually skipped rather than trusting flag names.
- Verify no secrets, tokens, or PII are hardcoded or logged (including `console.log(process.env...)` / `print(os.environ...)`).
- **Encode Repeated Fixes:** When a reviewer catches the same mistake twice across PRs, recommend encoding it into types/structure, lint/`qakit audit`, or a skill (in that order).
- Respect documented legacy exceptions in `AGENTS.md` — do not flag approved exceptions as blockers.
- End every review with a concise closing summary listing all reviewed files, severity counts, target-environment acceptance (`Target: VERIFIED | FAILED | NOT PERFORMED | NOT APPLICABLE`), and an explicit verdict (`Needs Work | Conditionally Acceptable | Approved`).
