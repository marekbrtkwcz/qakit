---
name: qa-hooks
description: Enforce qakit QA gates through Claude Code and GitHub Copilot hooks (heavy k6 kill switch on PreToolUse/preToolUse, preset lint/test gates on Stop/sessionEnd) instead of relying on prompt instructions.
---

# Agent Hooks — Claude Code & GitHub Copilot (Deterministic Gates)

## Non-Negotiable Rules
- **Never fight the hooks:** The `.claude/hooks/` scripts are the enforcement layer — a blocked `k6` command or a failing Stop gate is a hard signal, not a suggestion to retry with different flags.
- **Smoke-Only for Agents:** `block-heavy-k6.sh` is an allowlist on the `command` field: only `npm run smoke` or `k6 run [-e PROFILE=smoke] <script>` with no extra flags pass. Never add flags like `--vus`/`--stage`, env assignments like `K6_VUS=...`, or `QAKIT_HEAVY_OK=1` yourself (self-authorization is blocked); only a human or scheduled CI may set `QAKIT_HEAVY_OK=1` in their environment.
- **Config Protection:** `protect-qa-config.sh` blocks file-edit tools (`Write`/`Edit`/`MultiEdit`/`edit_file`/`write_file`) from modifying existing QA/linter/hook configs (`.qakit.json`, `.qakit.audit-baseline.json`, `.qakit.overlay.lock`, `.claude/settings.json`, `.agents/hooks.json`, `.github/hooks/qakit.json`, `.claude/hooks/*`, `biome.json`, `.golangci.yml`, `ruff.toml`, `eslint.config.*`, etc.) so agents fix source code/tests instead of weakening gates. This is a guardrail on file-edit tools, not a security boundary against shell redirection (`sed -i`). First-time creation stays allowed, except `.qakit.quarantine.json`, which is blocked even when missing because it makes failing gates non-blocking; humans can explicitly permit an edit via `QAKIT_CONFIG_EDIT_OK=1` or disable individual hooks via `QAKIT_DISABLED_HOOKS=config-protection,k6-kill-switch`.
- **Managed scripts & client configs:** `.claude/hooks/*.sh`, `.github/hooks/qakit.json` (Copilot), and `.agents/hooks.json` (Antigravity) are managed by qakit (`qakit sync` updates them); local edits will surface as drift.
- **Stop gate discipline:** `qa-gates.sh` runs the preset's typecheck and tests before a response can finish. Fix the failure instead of setting `QAKIT_HOOK_GATES=0`; that switch is reserved for humans. When `stop_hook_active` is set the hook allows the stop — use that response to fix the failures, do not try to end again unchanged. Gates are skipped automatically when the working tree has not changed since the last green run.
- **Config belongs to the repository:** `.claude/settings.json` is repository-owned. If it already exists, merge the qakit `hooks` block manually — never replace user settings. Dropping the qakit entries disables the gates; qakit warns exactly which hook is missing.
- **Managed scripts & Copilot config:** `.claude/hooks/*.sh` and `.github/hooks/qakit.json` are managed by qakit (`qakit sync` updates them); local edits will surface as drift.
