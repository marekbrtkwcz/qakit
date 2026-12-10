#!/usr/bin/env bash
# qakit kill switch (Claude Code PreToolUse, Bash matcher).
# Blocks heavy k6 profiles unless QAKIT_HEAVY_OK=1 is present in the command.
# Hook protocol: exit 0 allows the call, exit 2 blocks it and feeds stderr back.
set -u

INPUT="$(cat)"

case "$INPUT" in
*k6*) ;;
*) exit 0 ;;
esac

if printf '%s' "$INPUT" | grep -Eq 'PROFILE=(load|stress|spike|soak)' &&
  ! printf '%s' "$INPUT" | grep -Eq 'QAKIT_HEAVY_OK=1'; then
  echo "KILL SWITCH: heavy k6 profiles (load/stress/spike/soak) are human/CI-only." >&2
  echo "qa-perf-k6 rule: Smoke-Only for Agents. A human must run heavy profiles or pass QAKIT_HEAVY_OK=1 explicitly." >&2
  exit 2
fi

exit 0
