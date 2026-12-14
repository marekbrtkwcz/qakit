---
name: qa-bug-triage
description: Disciplined bug-triage and root-cause analysis (RCA) workflow connecting qa-triage, red-first regression tests (qa-writer), minimal fixes, qakit verify (green twice), and qa-review.
---

# QA Bug Triage & RCA Workflow (`qa-bug-triage`)

Use this skill when investigating a bug report, a failing CI gate, a production incident, or a flaky test.

## Bug vs. Spec/UI Change Gate (Test Maintenance)
Before changing any failing test's assertion, snapshot, or selector:
1. Inspect the production diff (`git diff` / `git log`) and contract/requirements (OpenAPI, PRD, test plan).
2. Cite the exact commit or spec proving the UI/API change was intentional.
3. **Fail closed:** Without proof of an intentional spec/UI change, treat the red test as a **Product Defect** — never rewrite assertions or selectors to make a broken app look green.

## 5-Step Bugfix Loop
1. **Triage & RCA (`qa-triage`, read-only):**
   - Run `qakit doctor` / `qakit status` if environment or config drift is plausible.
   - Narrow the failure with targeted gate runs (e.g., `qakit verify --gate <name> --fail-fast`), log/stack-trace inspection, race detectors (`go test -race`), debuggers (e.g., `dlv`), or `git bisect` for regressions.
   - Persist non-trivial investigations using `docs/bug-reports/TEMPLATE.md` as `docs/bug-reports/<id>.md`.
   - Enforce the **Approval Gate** before editing code.
2. **Red-First Regression Test (`qa-writer`):**
   - Write the smallest deterministic test that reproduces the confirmed root cause (typically a Negative/Boundary `NB-*` or State/Data Integrity `SD-*` case).
   - Run the test **before** applying the fix and confirm it fails for the exact expected reason.
3. **Minimal Fix:**
   - Apply the smallest targeted change that addresses the root cause (not just the symptom).
   - Never "fix" a failure by weakening assertions, silencing errors, adding blind sleeps, or skipping tests.
4. **Green-Twice Verification (`qakit verify`):**
   - Run the full repository quality gates twice in a row (`qakit verify` or the commands in `AGENTS.md`) to prove the fix holds and introduced no flakiness or regressions.
   - Respect the `qa-quality-gates` retry cap (**Max 3 Fix Attempts**): if a fix fails three times, stop and return to Step 1 (`qa-triage`) instead of guessing.
5. **Independent Audit (`qa-review`):**
   - Review the diff to confirm the regression test actually guards the root cause, no assertions were loosened, and no unrelated changes leaked in.
