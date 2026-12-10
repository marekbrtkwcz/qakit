#!/usr/bin/env bash
# qakit Stop hook (llm-evals preset): lint, typecheck, and deterministic smoke
# evals must pass before Claude finishes (never triggers paid EVAL_LIVE=1 runs).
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
if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  SIG="$( { git rev-parse HEAD 2>/dev/null; git diff HEAD 2>/dev/null; git ls-files --others --exclude-standard --exclude=.claude/hooks/.qa-gates-state 2>/dev/null | while IFS= read -r f; do printf '%s\n' "--- $f"; cat "$f" 2>/dev/null; done; } | sha256sum | cut -d' ' -f1)"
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
EVAL_LIVE=0 npm test >&2 || fail "npm test"
if [ -n "$SIG" ]; then mkdir -p "$STATE_DIR" && printf '%s' "$SIG" > "$STATE"; fi
echo "qakit gates passed (llm-evals)" >&2
exit 0
