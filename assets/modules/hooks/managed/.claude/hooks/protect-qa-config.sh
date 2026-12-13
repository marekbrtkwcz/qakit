#!/usr/bin/env bash
# qakit config-protection guard (Claude Code PreToolUse & GitHub Copilot preToolUse).
#
# Blocks agent edits to existing linter/formatter configs and qakit gate/baseline
# files (.qakit.json, .qakit.audit-baseline.json, .qakit.overlay.lock, biome.json,
# .golangci.yml, ruff.toml, eslint.config.*, etc.). First-time creation of a
# missing file stays allowed. A human can explicitly allow an edit by exporting
# QAKIT_CONFIG_EDIT_OK=1 or QAKIT_DISABLED_HOOKS=config-protection.
#
# Hook protocol: exit 0 allows the call, exit 2 blocks it and feeds stderr back.
set -uf

# Selective opt-out via comma-separated QAKIT_DISABLED_HOOKS.
case ",${QAKIT_DISABLED_HOOKS:-}," in
*,config-protection,*) exit 0 ;;
esac

if [ "${QAKIT_CONFIG_EDIT_OK:-0}" = "1" ]; then
  exit 0
fi

INPUT="$(cat)"

IS_COPILOT=0
IS_AGY=0
if [ "${QAKIT_HOOK_CLIENT:-}" = "agy" ] || printf '%s' "$INPUT" | grep -q '"hookEventName"'; then
  IS_AGY=1
elif [ "${QAKIT_HOOK_CLIENT:-}" = "copilot" ] || printf '%s' "$INPUT" | grep -q '"toolName"'; then
  IS_COPILOT=1
fi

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

# Resolve relative paths against CLAUDE_PROJECT_DIR when set.
CHECK_PATH="$TARGET"
case "$TARGET" in
  /* | [A-Za-z]:/* | [A-Za-z]:\\*) ;;
  *)
    if [ -n "${CLAUDE_PROJECT_DIR:-}" ]; then
      CHECK_PATH="${CLAUDE_PROJECT_DIR}/${TARGET}"
    fi
    ;;
esac

# First-time creation of a config file is allowed; only modifying an existing
# protected file is blocked.
if [ ! -e "$CHECK_PATH" ]; then
  exit 0
fi

BASE="$(basename "$TARGET")"
LOWER="$(printf '%s' "$BASE" | tr '[:upper:]' '[:lower:]')"

PROTECTED=0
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

if [ "$PROTECTED" = "0" ]; then
  exit 0
fi

MSG="CONFIG PROTECTION: refusing to modify existing QA/linter config '$BASE'. Fix the source code or tests instead of weakening quality gates or audit baselines. A human can export QAKIT_CONFIG_EDIT_OK=1 (or QAKIT_DISABLED_HOOKS=config-protection) when a legitimate config change is intended."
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
