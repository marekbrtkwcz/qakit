---
name: qa-workflow-routing
description: Choose between the full 4-stage QA pipeline (Planner -> Writer -> Refactor -> Review) and Fast-Track (Writer -> Quality Gates) based on task scope.
---

# QA Workflow Routing

## Full Pipeline (Default for New Coverage)
Use `qa-pipeline` (`qa-planner` -> `qa-writer` -> `qa-refactor` -> `qa-review`) when:
- Adding a new test suite, feature flow, or API contract coverage.
- Touching shared fixtures, Page Objects, or API client layers.
- Working on security, performance, or accessibility regression coverage.

## Fast-Track (Small Surgical Changes)
Use `qa-writer` -> `qa-quality-gates` directly when:
- Fixing a single broken selector or flaky assertion.
- Adding 1 small edge-case test to an existing, well-structured test file.
- Updating test data without changing architecture or shared helpers.

## Bugfix / RCA (When `bug-triage` Module Is Attached)
Use `qa-triage` -> `qa-writer` (red-first regression test) -> minimal fix -> `qakit verify` (2x green) -> `qa-review` when:
- Investigating a bug report, failing CI gate, regression, or flaky test whose root cause is not yet confirmed.
- Follow `qa-bug-triage` and persist non-trivial findings in `docs/bug-reports/<id>.md` using `docs/bug-reports/TEMPLATE.md`.

## Handoff Rules
- **Versioned Markdown Test Plans:** In full-pipeline runs, format the `qa-planner` specification using `docs/test-plans/TEMPLATE.md` and persist it at `docs/test-plans/<feature>.md` in Git before authoring code; `qa-writer` implements it 1:1 and `qa-review` audits traceability against it.
- **Make it work -> Make it right:** Never combine initial test authoring and architectural refactoring in the same pass when using the full pipeline.
- **Independent Review:** Run `qa-review` with a fresh context (ideally a different model) and enforce the Approval Gate before applying suggested changes.
