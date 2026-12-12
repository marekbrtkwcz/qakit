# Bug Report & RCA: <id-or-short-title>

> Save non-trivial investigations as `docs/bug-reports/<id>.md` during `qa-triage` before writing the regression test and fix (`qa-triage` -> `qa-writer` -> minimal fix -> `qakit verify` -> `qa-review`).

## 1. Summary & Classification
- **Ticket / Reference:** `<issue URL or CI run>`
- **Failure Class:** `Product Defect | Flaky / Concurrency | Environment / Drift | Test Defect`
- **Severity / Impact:** `<who or what is affected>`

## 2. Minimal Reproduction
- **Environment / Commit:** `<commit SHA, OS, runtime versions>`
- **Exact Command / Steps:**
  ```bash
  <minimal command or steps to reproduce>
  ```
- **Observed Result:** `<actual error, exit code, or wrong state>`
- **Expected Result:** `<spec-backed expected behavior>`

## 3. Evidence & Investigation
- **Logs / Stack Trace:** `<key lines only>`
- **Suspect Commits / Bisect:** `<git bisect result or recent touching commits>`
- **Hypotheses Tested:**
  | # | Hypothesis | Check Performed | Verdict (`CONFIRMED | REFUTED | UNVERIFIED`) |
  | :--- | :--- | :--- | :--- |
  | 1 | `<hypothesis>` | `<command / debugger / trace>` | `<verdict>` |

## 4. Confirmed Root Cause
- **Location:** `<file:line / symbol>`
- **Mechanism:** `<why the first invalid state transition happens>`

## 5. Fix & Verification Plan
- **Minimal Fix:** `<targeted production change>`
- **Red-First Regression Test (`qa-writer`):** `<test file + NB-*/SD-* scenario that fails before fix>`
- **Verification Gates:** `<qakit verify --gate ... / full green-twice run>`
