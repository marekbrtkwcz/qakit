#!/usr/bin/env bash
# qakit kill switch (Claude Code PreToolUse; Bash, PowerShell, and k6 MCP tools).
# Blocks heavy k6 runs — load/stress/spike/soak profiles, --vus above 10, or
# --duration above 10 minutes — unless QAKIT_HEAVY_OK=1 is set in the user's
# environment. An agent cannot self-authorize by typing QAKIT_HEAVY_OK=1 into
# the command it runs.
# Hook protocol: exit 0 allows the call, exit 2 blocks it and feeds stderr back.
set -u

INPUT="$(cat)"

case "$INPUT" in
*k6* | *K6*) ;;
*) exit 0 ;;
esac

deny() {
  echo "KILL SWITCH: $1" >&2
  echo "qa-perf-k6 rule: Smoke-Only for Agents. A human must run heavy profiles or export QAKIT_HEAVY_OK=1 in their own environment (settings/session env, not the command)." >&2
  exit 2
}

# The agent must not grant itself permission inside the command it is about to run.
if printf '%s' "$INPUT" | grep -Eq 'QAKIT_HEAVY_OK[[:space:]]*='; then
  deny "QAKIT_HEAVY_OK cannot be set inside the agent's command; it must come from the user's environment."
fi
if [ "${QAKIT_HEAVY_OK:-0}" = "1" ]; then
  exit 0
fi

# Heavy profile via env var or JSON field, case-insensitive, quotes tolerated:
# PROFILE=load, PROFILE="LOAD", -e 'PROFILE=stress', "profile": "soak", ...
# (JSON-escaped quotes arrive as \", so the separators also match backslashes.)
if printf '%s' "$INPUT" | grep -Eqi 'profile[":=[:space:]\\]{1,4}[\\"'"'"']{0,2}(load|stress|spike|soak)\b'; then
  deny "heavy k6 profile (load/stress/spike/soak) detected."
fi

# Explicit VUs above the smoke threshold: --vus 500, -u 200, "vus": 500.
VUS="$(printf '%s' "$INPUT" | grep -Eoi -- '--vus[=[:space:]]+[0-9]+|-u[[:space:]]+[0-9]+|"vus"[[:space:]]*:[[:space:]]*[0-9]+' | grep -Eo '[0-9]+' | head -1)"
if [ -n "$VUS" ] && [ "$VUS" -gt 10 ]; then
  deny "--vus $VUS exceeds the agent smoke threshold (10 VUs)."
fi

# Duration above 10 minutes: --duration 1h, -d 45m, "duration": "900s", 1h30m.
DUR="$(printf '%s' "$INPUT" | grep -Eoi -- '--duration[=[:space:]]+["'"'"']?[0-9]+(h|m|s)|-d[[:space:]]+["'"'"']?[0-9]+(h|m|s)|"duration"[[:space:]]*:[[:space:]]*["'"'"']?[0-9]+(h|m|s)' | grep -Eo '[0-9]+(h|m|s)' | head -1)"
if [ -n "$DUR" ]; then
  N="${DUR%[hms]}"
  case "$DUR" in
  *h) HEAVY=1 ;;
  *m) [ "$N" -gt 10 ] && HEAVY=1 ;;
  *s) [ "$N" -gt 600 ] && HEAVY=1 ;;
  esac
  if [ "${HEAVY:-0}" = "1" ]; then
    deny "--duration $DUR exceeds the agent smoke threshold (10m)."
  fi
fi

exit 0
