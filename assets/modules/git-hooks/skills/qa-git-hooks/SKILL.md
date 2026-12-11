---
name: qa-git-hooks
description: Enforce client-agnostic Git hook discipline (.githooks/pre-commit and .githooks/pre-push) and forbid AI agents from bypassing hooks with --no-verify.
---

# Client-Agnostic Git Hooks (Constraints Only)

## Setup
- Enable the managed hooks once per clone: `git config core.hooksPath .githooks`.
- `.githooks/pre-commit` checks staged diffs for leaked secret patterns and runs `qakit status --plain`.
- `.githooks/pre-push` runs `qakit audit --plain` (silent skips, expired waivers, lying tests) followed by `qakit verify --plain` ("green twice in a row") for the active preset or custom `verify.gates` in `.qakit.json`.
- Both hooks block with install instructions when `qakit` is missing from `PATH` — a gate that cannot run never reports green.

## Non-Negotiable Bans
- **Never Bypass Hooks:** AI agents are strictly forbidden from using `git commit --no-verify`, `git push --no-verify`, or setting `QAKIT_GIT_HOOKS=0` or `QAKIT_AUDIT=0`.
- **Fix Root Causes:** When a hook fails, resolve the underlying drift, secret leak, or failing gate and re-run cleanly.
