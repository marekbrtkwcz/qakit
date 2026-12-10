#!/usr/bin/env bash
# qakit kill switch (Claude Code PreToolUse; matcher Bash|PowerShell|mcp__k6__.*).
#
# Allowlist, not a blocklist: an agent may run only the smoke profile —
#   npm run smoke
#   k6 run [-e|--env] PROFILE=smoke <script>     (a bare `k6 run <script>` is
#   also fine: k6/profiles.ts defaults to smoke and blocks heavier profiles)
# with NO extra flags, env assignments, or stages. Everything else k6-related
# is blocked unless QAKIT_HEAVY_OK=1 is set in the user's environment — never
# inline in the command.
#
# Only the tool_input.command field is inspected. Never the raw input: a cwd
# named "k6-lab" or an image like grafana/k6 must not trigger or bypass this.
#
# Hook protocol: exit 0 allows the call, exit 2 blocks it and feeds stderr back.
set -u

INPUT="$(cat)"

deny() {
  echo "KILL SWITCH: $1" >&2
  echo "qa-perf-k6 rule: Smoke-Only for Agents. Allowed: 'npm run smoke' or 'k6 run [-e PROFILE=smoke] <script>' with no extra flags. A human must run heavy profiles or export QAKIT_HEAVY_OK=1 in their own environment (settings/session env, not the command)." >&2
  exit 2
}

# Extract tool_input.command from the hook JSON (perl ships with Git Bash and
# is standard on macOS/Linux). Unescape the common JSON escapes.
CMD=""
if printf '%s' "$INPUT" | grep -q '"command"'; then
  CMD="$(printf '%s' "$INPUT" | perl -0777 -ne 'if (/"command"\s*:\s*"((?:[^"\\]|\\.)*)"/s) { my $c = $1; $c =~ s/\\n/\n/g; $c =~ s/\\(["\\])/$1/g; print $c }' 2>/dev/null)"
  if [ -z "$CMD" ] && printf '%s' "$INPUT" | grep -qi 'k6'; then
    # Fail closed: a k6-related call whose command we could not parse is blocked.
    deny "could not parse the command field of a k6-related call."
  fi
fi

if [ -z "$CMD" ]; then
  # No command field (e.g. an MCP tool call): k6 MCP tools are for humans/CI.
  case "$INPUT" in
  *mcp__k6__* | *mcp_k6_* | *'"tool_name":"k6'* | *'"tool_name": "k6'*)
    deny "k6 MCP tool calls are not allowed for agents; run 'npm run smoke' via the shell instead." ;;
  esac
  exit 0
fi

# The agent must not grant itself permission inside the command it is about to run.
case "$CMD" in
*QAKIT_HEAVY_OK=*) deny "QAKIT_HEAVY_OK cannot be set inside the agent's command; it must come from the user's environment." ;;
esac
if [ "${QAKIT_HEAVY_OK:-0}" = "1" ]; then
  exit 0
fi

# Skip leading VAR=value assignments, but remember them: env-tuned k6 runs
# (K6_VUS=500 k6 run ...) must not slip through as a plain k6 run.
set -- $CMD
LEADENV=0
while [ $# -gt 0 ]; do
  case "$1" in
  *=*) LEADENV=1; shift ;;
  *) break ;;
  esac
done
FIRST="${1:-}"
shift

case "$FIRST" in
k6 | k6.exe | */k6 | */k6.exe)
  [ "$LEADENV" = "1" ] && deny "env assignments before k6 are not allowed in an agent run: $CMD"
  [ "${1:-}" = "run" ] || deny "only 'k6 run' is allowed for agents, got: $CMD"
  shift
  SCRIPT=""
  while [ $# -gt 0 ]; do
    case "$1" in
    -e | --env)
      [ "${2:-}" = "PROFILE=smoke" ] || deny "only PROFILE=smoke is allowed, got '${2:-}': $CMD"
      shift 2 ;;
    PROFILE=smoke | -e=PROFILE=smoke | --env=PROFILE=smoke)
      shift ;;
    -*) deny "extra flag '$1' is not allowed in an agent k6 run: $CMD" ;;
    *=*) deny "env assignment '$1' is not allowed in an agent k6 run: $CMD" ;;
    *)
      [ -z "$SCRIPT" ] || deny "multiple script arguments: $CMD"
      SCRIPT="$1"
      shift ;;
    esac
  done
  [ -n "$SCRIPT" ] || deny "k6 run without a script: $CMD"
  exit 0
  ;;
npm | npm.cmd | npx | npx.cmd)
  [ "${1:-}" = "run" ] || exit 0 # npm test / npm install / npx tsc ... are not k6 runs
  SCRIPT_NAME="${2:-}"
  if [ "$SCRIPT_NAME" = "smoke" ] && [ $# -eq 2 ]; then
    exit 0
  fi
  # Another npm script is fine unless it invokes k6 (checked in package.json).
  PKG="${CLAUDE_PROJECT_DIR:-.}/package.json"
  if [ -f "$PKG" ]; then
    SCRIPT_BODY="$(perl -0777 -ne 'BEGIN { $s = shift @ARGV } if (/"scripts"\s*:\s*\{(.*?)\}/s && $1 =~ /"\Q$s\E"\s*:\s*"([^"]*)"/s) { print $1 }' "$SCRIPT_NAME" "$PKG" 2>/dev/null)"
    if printf '%s' "$SCRIPT_BODY" | grep -qi 'k6'; then
      deny "npm run $SCRIPT_NAME invokes k6; only 'npm run smoke' is allowed for agents."
    fi
  fi
  exit 0
  ;;
*)
  # Any other command is not a k6 run (docker run grafana/k6, curl -u 5000, ...).
  exit 0
  ;;
esac
