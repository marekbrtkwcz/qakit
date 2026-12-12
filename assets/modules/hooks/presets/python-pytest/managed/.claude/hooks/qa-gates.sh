#!/usr/bin/env bash
# qakit Stop hook (python-pytest preset): ruff, mypy, and pytest must pass
# before Claude finishes.
# - QAKIT_HOOK_GATES=0 disables this gate temporarily.
# - stop_hook_active=true (Claude Code) prevents an infinite block loop.
# - Gates are skipped when the working tree is unchanged since the last green run.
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
  SIG="$( { git rev-parse HEAD 2>/dev/null; git diff HEAD 2>/dev/null;   git ls-files --others --exclude-standard --exclude=.claude/hooks/.qa-gates-state 2>/dev/null   | while IFS= read -r f; do printf '%s\n' "--- $f"; cat "$f" 2>/dev/null; done; } | sha256sum | cut -d' ' -f1)"
else
  SIG=""
fi
if [ -n "$SIG" ] && [ -f "$STATE" ] && [ "$(cat "$STATE" 2>/dev/null)" = "$SIG" ]; then
  echo "qakit gates skipped (working tree unchanged since the last green run)" >&2
  exit 0
fi
fail() { echo "qakit gates FAILED: $1" >&2; exit 2; }
# Run the tools where the project installed them, in the same order as
# `qakit verify`: uv.lock -> uv, poetry.lock -> Poetry, then .venv/venv,
# then PATH. `uv run --frozen` never rewrites uv.lock; --all-extras also
# installs dev tools declared as an optional extra.
if [ -f uv.lock ] && command -v uv >/dev/null 2>&1; then
  set -- uv run --frozen --all-extras
elif [ -f poetry.lock ] && command -v poetry >/dev/null 2>&1; then
  set -- poetry run
elif [ -x .venv/bin/python ]; then
  set -- .venv/bin/python -m
elif [ -x venv/bin/python ]; then
  set -- venv/bin/python -m
else
  set --
fi
"$@" ruff check . >&2 || fail "ruff check ."
"$@" mypy src tests >&2 || fail "mypy src tests"
"$@" pytest -q >&2 || fail "pytest -q"
if [ -n "$SIG" ]; then mkdir -p "$STATE_DIR" && printf '%s' "$SIG" > "$STATE"; fi
echo "qakit gates passed (python-pytest)" >&2
exit 0
