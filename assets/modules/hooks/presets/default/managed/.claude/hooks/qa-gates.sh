#!/usr/bin/env bash
# qakit Stop hook (ai-overlay preset): runs custom verify.gates from .qakit.json
# via `qakit verify --plain` when configured; otherwise exits 0.
# - QAKIT_HOOK_GATES=0 disables this gate temporarily.
# - stop_hook_active=true prevents an infinite block loop.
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
if [ ! -f ".qakit.json" ] || ! grep -q '"verify"' ".qakit.json"; then
  echo "qakit gates: none configured for preset ai-overlay (add verify.gates in .qakit.json to enable)" >&2
  exit 0
fi
if ! command -v qakit >/dev/null 2>&1; then
  # A missing qakit binary must block, not pass: verify.gates are configured,
  # yet nothing can run them.
  {
    echo "qakit gates BLOCKED: 'qakit' is not on PATH, so the configured verify.gates did not run."
    echo "  install: go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest"
    echo "           brew/scoop/winget manifests: https://github.com/marekbrtkwcz/qakit#-installation"
    echo "  deliberate bypass: QAKIT_HOOK_GATES=0"
  } >&2
  exit 2
fi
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
qakit verify --plain >&2 || { echo "qakit gates FAILED: qakit verify --plain" >&2; exit 2; }
if [ -n "$SIG" ]; then mkdir -p "$STATE_DIR" && printf '%s' "$SIG" > "$STATE"; fi
echo "qakit gates passed (ai-overlay custom verify.gates)" >&2
exit 0
