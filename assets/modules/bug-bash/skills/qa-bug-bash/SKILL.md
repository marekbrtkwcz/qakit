---
name: qa-bug-bash
description: Proactive exploratory QA and feature-map workflow. Interviews the repo to maintain docs/features/, runs branch-scoped charters, and requires a failing regression test before confirming any bug.
---

# Skill: Exploratory Bug Bash & Feature Map

Use this skill when proactively testing a new feature, running a pre-release bug bash, or verifying a branch before merging.

## 1. Interview the Repo, Not the User
Before asking questions or clicking around, inspect the repository to answer:
- **Surface & Entrypoints:** Web routes, API endpoints, mobile screens, or CLI commands.
- **Launch & Readiness:** Exact start command, ports, required env vars, seed scripts, and health check.
- **Auth & Personas:** Test accounts, roles, and session restoration flow.
- **Observable Side Effects:** Files written, DB rows inserted/updated, emails/webhooks emitted, logs.
- **Isolation:** Whether parallel runs can share state or require dedicated ports/DBs.

Ask the user only for details that cannot be observed from the codebase.

## 2. Maintain the Feature Map (`docs/features/`)
Keep one concise file per user-facing feature in `docs/features/<feature>.md` (following `docs/features/TEMPLATE.md`) and an index table in `docs/features/README.md` (`feature | route/entry | test file | status`).
Each feature file records:
- **Sub-features** (1 line each)
- **User POV** (route, navigation, required role/account)
- **Pinned Tests & Scenario IDs** (`CP-*`, `NB-*`, `SD-*` verified by `qakit trace`)
- **Proof & Side Effects** (observable UI/API outcome plus persisted state)
- **Exploratory Charters** (1–2 focused one-sentence goals per feature)
- **Gotchas** (known local limitations that look broken but are not)

## 3. Run Branch-Scoped Exploratory Charters
1. Scope to recent changes first (`git diff --stat origin/main...HEAD` or `git log -n 10 --oneline`).
2. Execute charters covering:
   - First-time / unauthenticated / unauthorized personas
   - Boundary inputs, empty states, retries, back/refresh navigation
   - Responsive viewports (desktop, tablet, mobile) for UI surfaces
   - Observable side effects (not just HTTP 200 or visual toast)
3. Record every candidate finding with exact reproduction steps and evidence (screenshot, trace, HTTP payload, or log snippet — never log raw secrets).

## 4. Strict Proof Bar (Bug = Failing Regression Test)
- A candidate finding is **not** confirmed as a bug until reproduced by a deterministic, failing regression test (`qa-writer` red-first).
- Follow **Proof Standards**: exercise the real user path, assert real business outcomes and side effects, and verify what dry-run/safe modes actually skip.
- After the fix, run `qakit audit --plain` and `qakit verify --plain` (green twice), then clean up any temporary seeded accounts or scratch files without deleting evidence.
