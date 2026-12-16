---
name: qa-pipeline
description: Orchestrate the end-to-end QA test pipeline (qa-planner -> qa-writer -> qa-refactor -> qa-review) for new test suites or coverage across API, Web E2E, Mobile, Performance, Security, WCAG, and unit tests. Use when asked to generate, create, or write tests end-to-end, or when invoked explicitly as qa-pipeline.
---

# QA Pipeline Orchestrator

Single entry point for executing the full 4-stage `qakit` workflow end-to-end without skipping quality gates or merging authoring with refactoring.

## Step 0 — Scope, Precedence & Routing
1. **Local Precedence:** Read `AGENTS.md` first — repository rules always override global skills.
2. **Active Domain Skills:** Identify the repo's active preset and module skills (e.g., `qa-api-testing`, `qa-web-e2e`, `qa-mobile-e2e`, `qa-perf-k6`, `qa-security-reg`, `qa-ux-wcag`, `qa-go-api`, `qa-python-pytest`, `qa-vitest`, `qa-pact`, `qa-llm-evals`, `qa-web-scraping`) and apply their conventions in every stage.
3. **Route Exceptions Before Starting:**
   - **Bug report / failing test / regression:** When the `bug-triage` module is attached, switch to `qa-bug-triage` (`qa-triage` -> red-first regression test -> minimal fix -> `qakit verify` -> `qa-review`); otherwise run a manual RCA plus a red-first regression test inline.
   - **Flaky / nondeterministic test:** Run `qa-flaky-hunter` first before editing test code.
   - **Tiny 1-file surgical edit:** Use Fast-Track in `qa-workflow-routing` (`qa-writer` -> `qa-quality-gates`).
4. **Missing Target Context:** If endpoints, OpenAPI specs, or flows are not provided, inspect the repository (routes, schemas, existing tests) first; ask at most one concise clarifying question only if critical context is still missing.

## Stage 1 — Plan (`qa-planner`)
- Produce a concise, risk-based test specification using `docs/test-plans/TEMPLATE.md` with explicit scenario IDs (`CP-*`, `NB-*`, `SD-*`).
- **Persist the plan to `docs/test-plans/<feature>.md` yourself (the orchestrator, or `qa-writer` if delegated):** the `qa-planner` agent is read-only (`tools: Read, Grep, Glob`) and cannot write files — it only returns the specification text.
- **Gate:** Do not write test code during Stage 1.

## Stage 2 — Make It Work (`qa-writer`)
- Implement the planned scenarios 1:1 in minimal, working form (single file first where applicable), following the active preset/module skills and `qa-quality-gates`.
- **Gate:** Run `qakit audit --plain` (0 unwaived findings) and `qakit verify --plain` (**green twice in a row**). Max 3 targeted fix attempts — if still failing, STOP and report the failure output and root-cause hypothesis.
- Do not combine architectural refactoring into Stage 2.

## Stage 3 — Make It Right (`qa-refactor`)
- Refactor the passing tests into the repository's target architecture (Page/Screen Objects, API clients, fixtures, data builders) without changing test behavior or weakening assertions.
- **Gate:** Re-run `qakit audit --plain` and `qakit verify --plain` (**green twice in a row**).

## Stage 4 — Independent Review & Approval Gate (`qa-review`)
- Run `qa-review` in a **fresh context** (delegate to a separate subagent whenever the AI client supports subagents; otherwise perform an explicit, adversarial review pass against the written files from scratch).
- Audit traceability against `docs/test-plans/<feature>.md`, `AGENTS.md`, and `qa-quality-gates`.
- **Approval Gate:** Report review findings first and **STOP** — wait for explicit user approval before applying any review-suggested edits.
- Report local verification (`qakit verify` / `qakit audit`) separately from target-environment acceptance (`Target: VERIFIED | FAILED | NOT PERFORMED | NOT APPLICABLE`).
