#!/usr/bin/env bash
# qakit Stop hook (perf-k6 preset): typecheck and the smoke profile must pass
# before Claude finishes.
# - QAKIT_HOOK_GATES=0 disables this gate temporarily.
# - stop_hook_active=true (Claude Code) means the agent already continued once
#   because of this hook; allowing the stop prevents an infinite block loop.
# - Gates are skipped when the working tree is unchanged since the last green
#   run, so the full suite is not re-run after every single response.
set -u
if [ "${QAKIT_HOOK_GATES:-1}" = "0" ]; then
  echo "qakit gates skipped (QAKIT_HOOK_GATES=0)" >&2
  exit 0
fi
INPUT="$(cat || true)"
if printf '%s' "$INPUT" | grep -Eq '"stop_hook_active"[[:space:]]*:[[:space:]]*true'; then
  echo "qakit gates: allowing stop (stop_hook_active is set — fix the failures before the next response)" >&2
  exit 0
fi
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
STATE_DIR=".claude/hooks"
STATE="$STATE_DIR/.qa-gates-state"
# Signature covers HEAD, tracked diffs, and untracked file contents — names alone would miss
# an edit inside an already-modified file. The state file is excluded (and gitignored).
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  SIG="$( { git rev-parse HEAD 2>/dev/null; git diff HEAD 2>/dev/null;   git ls-files --others --exclude-standard --exclude=.claude/hooks/.qa-gates-state 2>/dev/null   | while IFS= read -r f; do printf '%s\n' "--- $f"; cat "$f" 2>/dev/null; done; } | sha256sum | cut -d' ' -f1)"
else
  SIG=""
fi
if [ -n "$SIG" ] && [ -f "$STATE" ] && [ "$(cat "$STATE" 2>/dev/null)" = "$SIG" ]; then
  echo "qakit gates skipped (working tree unchanged since the last green run)" >&2
  exit 0
fi
fail() { echo "qakit gates FAILED: $1" >&2; exit 2; }
npm run lint >&2 || fail "npm run lint"
npm run typecheck >&2 || fail "npm run typecheck"
npm test >&2 || fail "npm test"
npm run smoke >&2 || fail "npm run smoke (k6 smoke profile)"
if [ -n "$SIG" ]; then mkdir -p "$STATE_DIR" && printf '%s' "$SIG" > "$STATE"; fi
echo "qakit gates passed (perf-k6)" >&2
exit 0
