---
name: qa-hooks
description: Enforce qakit QA gates through Claude Code hooks (heavy k6 kill switch on PreToolUse, preset lint/test gates on Stop) instead of relying on prompt instructions.
---

# Claude Code Hooks (Deterministic Gates)

## Non-Negotiable Rules
- **Never fight the hooks:** The `.claude/hooks/` scripts are the enforcement layer — a blocked `k6` command or a failing Stop gate is a hard signal, not a suggestion to retry with different flags.
- **Smoke-Only for Agents:** `block-heavy-k6.sh` is an allowlist on the `command` field: only `npm run smoke` or `k6 run [-e PROFILE=smoke] <script>` with no extra flags pass. Never add flags like `--vus`/`--stage`, env assignments like `K6_VUS=...`, or `QAKIT_HEAVY_OK=1` yourself (self-authorization is blocked); only a human or scheduled CI may set `QAKIT_HEAVY_OK=1` in their environment.
- **Stop gate discipline:** `qa-gates.sh` runs the preset's typecheck and tests before a response can finish. Fix the failure instead of setting `QAKIT_HOOK_GATES=0`; that switch is reserved for humans. If the hook reports that `qakit` is missing from `PATH`, install it (`go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest`) — never work around it by deleting the gates from `.qakit.json`. When `stop_hook_active` is set the hook allows the stop — use that response to fix the failures, do not try to end again unchanged. Gates are skipped automatically when the working tree has not changed since the last green run.
- **Config belongs to the repository:** `.claude/settings.json` is repository-owned. If it already exists, merge the qakit `hooks` block manually — never replace user settings. Dropping the qakit entries disables the gates; qakit warns exactly which hook is missing.
- **Managed scripts:** `.claude/hooks/*.sh` are managed by qakit (`qakit sync` updates them); local edits will surface as drift.
