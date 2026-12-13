#!/usr/bin/env bash
# qakit config-protection guard (Claude Code PreToolUse, GitHub Copilot
# preToolUse, and Antigravity PreToolUse).
#
# Blocks agent edits to existing linter/formatter configs, qakit gate/baseline
# files (.qakit.json, .qakit.audit-baseline.json, .qakit.overlay.lock), and the
# hook configs/scripts themselves (.claude/settings.json, .agents/hooks.json,
# .github/hooks/qakit.json, .claude/hooks/*). First-time creation of a missing
# file stays allowed, except .qakit.quarantine.json, which is blocked even
# when it does not exist yet (creating it silences failing gates). This is a guardrail against accidental edits via file-edit
# tools, not a security boundary against shell redirection. A human can
# explicitly allow an edit by exporting QAKIT_CONFIG_EDIT_OK=1 or
# QAKIT_DISABLED_HOOKS=config-protection.
#
# Hook protocol:
#   Claude Code: exit 0 allows, exit 2 blocks (stderr fed back)
#   Copilot:     exit 0 allows, exit 2 + {"permissionDecision":"deny",...}
#   Antigravity: exit 0 + {"decision":"deny","reason":"..."}
set -uf

# Selective opt-out via comma-separated QAKIT_DISABLED_HOOKS.
case ",${QAKIT_DISABLED_HOOKS:-}," in
*,config-protection,*) exit 0 ;;
esac

if [ "${QAKIT_CONFIG_EDIT_OK:-0}" = "1" ]; then
  exit 0
fi

INPUT="$(cat)"

# Explicit QAKIT_HOOK_CLIENT always takes precedence over payload sniffing:
# Copilot payloads can carry "hookEventName" too, so sniffing first would
# misclassify Copilot as Antigravity and exit 0 (allowing the edit).
IS_COPILOT=0
IS_AGY=0
case "${QAKIT_HOOK_CLIENT:-}" in
  agy)     IS_AGY=1 ;;
  copilot) IS_COPILOT=1 ;;
  claude)  ;;
  *)
    if printf '%s' "$INPUT" | grep -q '"toolName"'; then
      IS_COPILOT=1
    elif printf '%s' "$INPUT" | grep -q '"hookEventName"'; then
      IS_AGY=1
    fi
    ;;
esac

# Derive the repository root from CLAUDE_PROJECT_DIR when set, otherwise from
# this script's location (.claude/hooks/protect-qa-config.sh -> ../..). This
# keeps relative paths working even when Antigravity runs hooks with cwd=.agents/.
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="${CLAUDE_PROJECT_DIR:-$(cd "$SCRIPT_DIR/../.." && pwd)}"

# Extract target file path from Claude Code (tool_input.file_path / path),
# Antigravity (toolCall.args.Path / TargetFile), or GitHub Copilot
# (toolArgs.file_path / path / filePath, object or stringified).
TARGET="$(printf '%s' "$INPUT" | perl -0777 -ne '
  my $in = $_;
  sub extract_path {
    my ($s) = @_;
    if ($s =~ /"(?:file_path|filePath|path|Path|TargetFile)"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
      my $p = $1;
      $p =~ s/\\u([0-9a-fA-F]{4})/chr(hex($1))/ge;
      $p =~ s/\\(["\\])/$1/g;
      return $p;
    }
    return "";
  }
  if ($in =~ /"toolArgs"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
    my $args = $1;
    $args =~ s/\\(["\\])/$1/g;
    $args =~ s/\\u([0-9a-fA-F]{4})/chr(hex($1))/ge;
    my $p = extract_path($args);
    if ($p ne "") { print $p; exit 0; }
  }
  my $p = extract_path($in);
  print $p if $p ne "";
' 2>/dev/null)"

if [ -z "$TARGET" ]; then
  exit 0
fi

# Resolve relative paths against REPO_ROOT (falling back to current PWD).
CHECK_PATH="$TARGET"
case "$TARGET" in
  /* | [A-Za-z]:/* | [A-Za-z]:\\*) ;;
  *)
    if [ -e "${REPO_ROOT}/${TARGET}" ]; then
      CHECK_PATH="${REPO_ROOT}/${TARGET}"
    elif [ -e "$TARGET" ]; then
      CHECK_PATH="$TARGET"
    else
      CHECK_PATH="${REPO_ROOT}/${TARGET}"
    fi
    ;;
esac

NORM_PATH="$(printf '%s' "$TARGET" | tr '\\' '/')"
LOWER_PATH="$(printf '%s' "$NORM_PATH" | tr '[:upper:]' '[:lower:]')"
BASE="$(basename "$NORM_PATH")"
LOWER="$(printf '%s' "$BASE" | tr '[:upper:]' '[:lower:]')"

PROTECTED=0
# .qakit.quarantine.json makes failing gates non-blocking, so even creating it
# is a gate-weakening change: it is protected whether or not it exists yet.
if [ "$LOWER" = ".qakit.quarantine.json" ]; then
  PROTECTED=1
# First-time creation of any other config file is allowed; only modifying an
# existing protected file is blocked.
elif [ ! -e "$CHECK_PATH" ]; then
  exit 0
fi

case "$LOWER_PATH" in
  .claude/settings.json | */.claude/settings.json | \
  .agents/hooks.json | */.agents/hooks.json | \
  .github/hooks/qakit.json | */.github/hooks/qakit.json | \
  .claude/hooks/* | */.claude/hooks/*)
    PROTECTED=1
    ;;
esac

if [ "$PROTECTED" = "0" ]; then
  case "$LOWER" in
    .qakit.json | .qakit.audit-baseline.json | .qakit.overlay.lock | \
    biome.json | biome.jsonc | .biome.json | .biome.jsonc | \
    .golangci.yml | .golangci.yaml | \
    ruff.toml | .ruff.toml | \
    .eslintrc | .eslintrc.* | eslint.config.* | .eslintignore | \
    .prettierrc | .prettierrc.* | prettier.config.* | .prettierignore | \
    .stylelintrc | .stylelintrc.* | stylelint.config.* | .stylelintignore | \
    .markdownlint.* | .markdownlintrc | .markdownlint-cli2.* | .markdownlintignore | \
    .shellcheckrc)
      PROTECTED=1
      ;;
  esac
fi

if [ "$PROTECTED" = "0" ]; then
  exit 0
fi

MSG="CONFIG PROTECTION: refusing to modify existing QA/linter/hook config '$BASE'. Fix the source code or tests instead of weakening quality gates or audit baselines. A human can export QAKIT_CONFIG_EDIT_OK=1 (or QAKIT_DISABLED_HOOKS=config-protection) when a legitimate config change is intended."
echo "$MSG" >&2
if [ "$IS_AGY" = "1" ]; then
  ESCAPED="$(printf '%s' "$MSG" | perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\r/\\r/g; s/\n/\\n/g; s/\t/\\t/g' 2>/dev/null || printf 'CONFIG PROTECTION: protected config edit blocked')"
  printf '{"decision":"deny","reason":"%s"}\n' "$ESCAPED"
  exit 0
fi
if [ "$IS_COPILOT" = "1" ]; then
  ESCAPED="$(printf '%s' "$MSG" | perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\r/\\r/g; s/\n/\\n/g; s/\t/\\t/g' 2>/dev/null || printf 'CONFIG PROTECTION: protected config edit blocked')"
  printf '{"permissionDecision":"deny","permissionDecisionReason":"%s"}\n' "$ESCAPED"
fi
exit 2
