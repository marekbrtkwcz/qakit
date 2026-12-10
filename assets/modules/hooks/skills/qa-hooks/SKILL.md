---
name: qa-hooks
description: Enforce qakit QA gates through Claude Code hooks (heavy k6 kill switch on PreToolUse, preset lint/test gates on Stop) instead of relying on prompt instructions.
---

# Claude Code Hooks (Deterministic Gates)

## Non-Negotiable Rules
- **Never fight the hooks:** The `.claude/hooks/` scripts are the enforcement layer — a blocked `k6` command or a failing Stop gate is a hard signal, not a suggestion to retry with different flags.
- **Smoke-Only for Agents:** `block-heavy-k6.sh` rejects `PROFILE=load|stress|spike|soak` without `QAKIT_HEAVY_OK=1`. Never add `QAKIT_HEAVY_OK=1` yourself; only a human or scheduled CI may.
- **Stop gate discipline:** `qa-gates.sh` runs the preset's typecheck and tests before a response can finish. Fix the failure instead of setting `QAKIT_HOOK_GATES=0`; that switch is reserved for humans.
- **Config belongs to the repository:** `.claude/settings.json` is repository-owned. If it already exists, merge the qakit `hooks` block manually — never replace user settings.
- **Managed scripts:** `.claude/hooks/*.sh` are managed by qakit (`qakit sync` updates them); local edits will surface as drift.
