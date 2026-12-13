#!/usr/bin/env bash
# qakit kill switch (Claude Code PreToolUse & GitHub Copilot preToolUse).
#
# HELPER, not the authority: the authoritative kill switch runs inside the k6
# process itself (k6/profiles.ts assertAgentLoadLimits + selectProfile), because
# k6 exposes every CLI flag as a K6_* env var — `k6 run --vus 500 x.ts`,
# `npm run smoke -- --vus 500`, `yarn smoke --vus 500` and
# `$env:K6_VUS=500; npm run smoke` all surface there as K6_VUS and are refused
# without QAKIT_HEAVY_OK=1. This hook only fast-blocks the obvious encodings.
#
# As a helper it must never false-positive: only segments whose HEAD is a k6
# executor (k6, npm/yarn/pnpm run, or a wrapper like sudo/npx/bash -c) are
# inspected. `cd k6`, `git add k6`, `grep -rn k6 docs`,
# `git commit -m "fix k6 thresholds"` are not k6 runs and stay allowed.
#
# Allowed for agents: `npm run smoke` (and yarn/pnpm equivalents) with NO
# extra arguments, or `k6 run [-e PROFILE=smoke] <script>` with no extra
# flags, env assignments, or stages. Anything heavier is blocked here AND in
# the script unless QAKIT_HEAVY_OK=1 is set in the user's environment — never
# inline in the command.
#
# Only the tool_input.command field is inspected. Never the raw input: a cwd
# named "k6-lab" or an image like grafana/k6 must not trigger or bypass this.
#
# Hook protocol: exit 0 allows the call, exit 2 blocks it and feeds stderr back.
set -uf

# Selective opt-out via comma-separated QAKIT_DISABLED_HOOKS (human/CI only).
case ",${QAKIT_DISABLED_HOOKS:-}," in
*,k6-kill-switch,*) exit 0 ;;
esac

INPUT="$(cat)"

# Explicit QAKIT_HOOK_CLIENT always takes precedence over payload sniffing:
# Copilot payloads can carry "hookEventName" too, so sniffing first would
# misclassify Copilot as Antigravity and exit 0 (allowing the command).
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

deny() {
  MSG="KILL SWITCH: $1"
  echo "$MSG" >&2
  echo "qa-perf-k6 rule: Smoke-Only for Agents. Allowed: 'npm run smoke' or 'k6 run [-e PROFILE=smoke] <script>' with no extra flags. The same limit is enforced inside the k6 script itself (K6_VUS cap in k6/profiles.ts). A human must run heavy profiles or export QAKIT_HEAVY_OK=1 in their own environment (settings/session env, not the command)." >&2
  if [ "$IS_AGY" = "1" ]; then
    ESCAPED="$(printf '%s' "$MSG" | perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\r/\\r/g; s/\n/\\n/g; s/\t/\\t/g' 2>/dev/null || printf 'KILL SWITCH: heavy k6 run blocked')"
    printf '{"decision":"deny","reason":"%s"}\n' "$ESCAPED"
    exit 0
  fi
  if [ "$IS_COPILOT" = "1" ]; then
    ESCAPED="$(printf '%s' "$MSG" | perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\r/\\r/g; s/\n/\\n/g; s/\t/\\t/g' 2>/dev/null || printf 'KILL SWITCH: heavy k6 run blocked')"
    printf '{"permissionDecision":"deny","permissionDecisionReason":"%s"}\n' "$ESCAPED"
  fi
  exit 2
}

# Extract command from Claude Code (tool_input.command), Antigravity
# (toolCall.args.CommandLine), or GitHub Copilot (toolArgs.command — both
# object and JSON-stringified toolArgs forms).
# perl ships with Git Bash and is standard on macOS/Linux.
CMD=""
if printf '%s' "$INPUT" | grep -Eq '(\\"command\\"|\"command\"|\"CommandLine\")'; then
  CMD="$(printf '%s' "$INPUT" | perl -0777 -ne '
    my $in = $_;
    if ($in =~ /"toolArgs"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
      my $args = $1;
      $args =~ s/\\(["\\])/$1/g;
      $args =~ s/\\u([0-9a-fA-F]{4})/chr(hex($1))/ge;
      if ($args =~ /"command"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
        my $c = $1;
        $c =~ s/\\u([0-9a-fA-F]{4})/chr(hex($1))/ge;
        $c =~ s/\\n/\n/g;
        $c =~ s/\\(["\\])/$1/g;
        print $c;
        exit 0;
      }
    }
    if ($in =~ /"(?:command|CommandLine)"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
      my $c = $1;
      $c =~ s/\\u([0-9a-fA-F]{4})/chr(hex($1))/ge;
      $c =~ s/\\n/\n/g;
      $c =~ s/\\(["\\])/$1/g;
      print $c;
    }
  ' 2>/dev/null)"
  if [ -z "$CMD" ] && printf '%s' "$INPUT" | grep -qi 'k6'; then
    # Fail closed: a k6-related call whose command we could not parse is blocked.
    deny "could not parse the command field of a k6-related call."
  fi
fi

if [ -z "$CMD" ]; then
  # No command field (e.g. an MCP tool call): k6 MCP tools that execute runs are
  # for humans/CI; read-only tools (docs search, help, listings) stay allowed.
  case "$INPUT" in
  *mcp__k6__* | *mcp_k6_* | *'"tool_name":"k6'* | *'"tool_name": "k6'* | *'"toolName":"k6'* | *'"toolName": "k6'*)
    TNAME="$(printf '%s' "$INPUT" | perl -0777 -ne 'if (/(?:mcp[_]{1,2}k6[_]{1,2}|"tool(?:_name|Name)"\s*:\s*"k6[_-]?)([A-Za-z0-9_-]+)/i) { print lc $1 }' 2>/dev/null)"
    case "$TNAME" in
      *doc*|*search*|*help*|*list*|*get*|*query*|*info*) exit 0 ;;
      *) deny "k6 MCP tool '$TNAME' is not allowed for agents; run 'npm run smoke' via the shell instead." ;;
    esac
    ;;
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

# Block command substitutions / backticks that reference k6 (fail closed).
if printf '%s' "$CMD" | grep -Eq '(\$\([^)]*k6|`[^`]*k6)'; then
  deny "command substitution invoking k6 is not allowed in an agent run: $CMD"
fi

# Split CMD into segments (unquoted &&, ||, ;, |, &, newline) and inspect only
# segments headed by a k6 executor. Benign commands that merely mention k6
# (cd k6, git add k6, grep -rn k6 docs, git commit -m "fix k6 thresholds")
# have a different head and are allowed — the in-script kill switch still
# guards the actual run.
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="${CLAUDE_PROJECT_DIR:-$(cd "$SCRIPT_DIR/../.." && pwd)}"
PKG="${REPO_ROOT}/package.json"
REASON="$(perl -e '
use strict;
use warnings;

my ($cmd, $pkg) = @ARGV;

sub script_uses_k6 {
  my ($name) = @_;
  return 0 if !defined($name) || $name eq "" || !-f $pkg;
  open my $fh, "<", $pkg or return 0;
  local $/;
  my $json = <$fh>;
  close $fh;
  if ($json =~ /"scripts"\s*:\s*\{(.*?)\}/s) {
    my $block = $1;
    if ($block =~ /"\Q$name\E"\s*:\s*"((?:[^"\\]|\\.)*)"/s) {
      return $1 =~ /k6/i ? 1 : 0;
    }
  }
  return 0;
}

sub is_k6_head      { return $_[0] =~ m{^(?:.*[/\\])?k6(?:\.exe)?$}i }
sub is_npm_head     { return $_[0] =~ m{^(?:.*[/\\])?npm(?:\.cmd)?$}i }
sub is_yarnpnpm_head{ return $_[0] =~ m{^(?:.*[/\\])?(?:yarn|pnpm)(?:\.cmd)?$}i }
sub is_wrapper_head { return $_[0] =~ m{^(?:.*[/\\])?(?:sudo|time|timeout|nice|nohup|npx|strace|env|bash|sh|dash|zsh|pwsh|powershell)(?:\.exe)?$}i }
my @shell_kw = qw(if then else elif fi do done while until);
# Shell control-flow keywords are transparent: `if true; then k6 run ...; fi` must be inspected at the k6 segment, not skipped because its head is "then".
sub token_is_k6     { return $_[0] =~ m{^(?:.*[/\\])?k6(?:\.exe)?$}i }
sub token_tunes_k6  { return $_[0] =~ /^K6_[A-Za-z0-9_]*=/i }
sub token_says_k6   { return $_[0] =~ /(?:^|[^A-Za-z0-9])k6(?:[^A-Za-z0-9]|$)/i }

# Split into segments of unquoted tokens on shell control operators.
my @segments;
my @cur;
my $tok = "";
my $in_tok = 0;
my $quote = "";
my @chars = split //, $cmd;
my $i = 0;
while ($i < @chars) {
  my $c = $chars[$i];
  if ($quote ne "") {
    if ($quote eq "\x27") {
      if ($c eq "\x27") { $quote = ""; } else { $tok .= $c; }
    } else {
      if ($c eq "\\" && $i + 1 < @chars) { $i++; $tok .= $chars[$i]; }
      elsif ($c eq "\"") { $quote = ""; }
      else { $tok .= $c; }
    }
    $i++;
    next;
  }
  if ($c eq "\\" && $i + 1 < @chars) {
    $in_tok = 1;
    $i++;
    $tok .= $chars[$i];
    $i++;
    next;
  }
  if ($c eq "\x27" || $c eq "\"") {
    $in_tok = 1;
    $quote = $c;
    $i++;
    next;
  }
  if ($c =~ /[ \t\r]/) {
    if ($in_tok) { push @cur, $tok; $tok = ""; $in_tok = 0; }
    $i++;
    next;
  }
  if ($c eq "\n" || $c eq ";" || $c eq "|" || $c eq "&") {
    if ($in_tok) { push @cur, $tok; $tok = ""; $in_tok = 0; }
    if (@cur) { push @segments, [@cur]; @cur = (); }
    if (($c eq "|" || $c eq "&") && $i + 1 < @chars && $chars[$i + 1] eq $c) {
      $i++;
    }
    $i++;
    next;
  }
  $in_tok = 1;
  $tok .= $c;
  $i++;
}
if ($in_tok) { push @cur, $tok; }
if (@cur) { push @segments, [@cur]; }

for my $seg (@segments) {
  my @args = @$seg;
  next unless @args;

  # PowerShell env assignment as its own segment: $env:K6_VUS=500; npm run smoke
  if ($args[0] =~ /\$env:\s*(K6_[A-Za-z0-9_]*|PROFILE|QAKIT_HEAVY_OK)\s*=/i) {
    print "PowerShell env assignment tuning a k6 run is not allowed in an agent command: $cmd";
    exit 0;
  }
  # export/set of run-tuning variables as its own segment: export PROFILE=load && npm run smoke
  if (($args[0] eq "export" || $args[0] eq "set") && @args > 1 && $args[1] =~ /^(K6_[A-Za-z0-9_]*|PROFILE|QAKIT_HEAVY_OK)\s*=/i) {
    print "exporting run-tuning variables is not allowed in an agent command: $cmd";
    exit 0;
  }

  # Strip leading shell keywords (if true; then ...; fi) so the real head is seen.
  while (@args && grep { $_ eq $args[0] } @shell_kw) {
    shift @args;
  }
  next unless @args;

  # Strip leading VAR=val assignments and `env` wrappers; remember if any were
  # present — before a k6 run they would tune it (K6_VUS=500 npm run smoke).
  my $lead_env = 0;
  while (@args) {
    if ($args[0] =~ /^[A-Za-z_][A-Za-z0-9_]*=/) {
      $lead_env = 1;
      shift @args;
    } elsif ($args[0] eq "env" || $args[0] =~ m{[/\\]env$}) {
      shift @args;
      while (@args && ($args[0] =~ /^-/ || $args[0] =~ /^[A-Za-z_][A-Za-z0-9_]*=/)) {
        $lead_env = 1;
        shift @args;
      }
    } else {
      last;
    }
  }
  next unless @args;

  # Container runtimes are out of scope: `docker run grafana/k6 ...` is not an agent k6 run.
  my $head = $args[0];
  if ($head =~ m{(?:^|[/\\])(?:docker|podman|nerdctl)(?:\.exe)?$}i) {
    next;
  }

  my $is_k6      = is_k6_head($head);
  my $is_npm     = is_npm_head($head);
  my $is_yarnpnpm = is_yarnpnpm_head($head);
  # npm/pnpm exec, pnpm dlx, and `pnpm k6 ...` (package manager used as a
  # wrapper) fail closed like any other wrapper.
  my $is_wrapper = is_wrapper_head($head)
    || (($is_npm || $is_yarnpnpm) && ($args[1] // "") =~ /^(exec|dlx)$/i);

  # Anything not headed by a k6 executor is not a k6 run — allow it.
  if (!$is_k6 && !$is_npm && !$is_yarnpnpm && !$is_wrapper) {
    next;
  }
  shift @args; # drop the head token; the branches below inspect the rest

  # Wrappers (sudo, timeout, npx, bash -c, npm exec, pnpm k6, ...) fail closed
  # when k6 hides behind them — regardless of any leading env assignments.
  if ($is_wrapper) {
    if (grep { token_is_k6($_) || token_tunes_k6($_) || (defined $_ && /\s/ && token_says_k6($_)) } @args) {
      print "k6 behind a wrapper ($head) is not allowed in an agent run: $cmd";
      exit 0;
    }
    next;
  }

  if ($is_k6) {
    # Env assignments in front of k6 would tune the run.
    if ($lead_env) {
      print "env assignments before k6 are not allowed in an agent run: $cmd";
      exit 0;
    }
    my $sub = shift @args;
    if (!defined $sub || $sub ne "run") {
      print "only \x27k6 run\x27 is allowed for agents, got: $cmd";
      exit 0;
    }
    my $script = "";
    while (@args) {
      my $a = shift @args;
      if ($a eq "-e" || $a eq "--env") {
        my $val = shift @args;
        if (!defined $val || $val ne "PROFILE=smoke") {
          my $shown = defined($val) ? $val : "";
          print "only PROFILE=smoke is allowed, got \x27$shown\x27: $cmd";
          exit 0;
        }
      } elsif ($a eq "PROFILE=smoke" || $a eq "-e=PROFILE=smoke" || $a eq "--env=PROFILE=smoke") {
        # allowed
      } elsif ($a =~ /^-/) {
        print "extra flag \x27$a\x27 is not allowed in an agent k6 run: $cmd";
        exit 0;
      } elsif ($a =~ /=/) {
        print "env assignment \x27$a\x27 is not allowed in an agent k6 run: $cmd";
        exit 0;
      } else {
        if ($script ne "") {
          print "multiple script arguments: $cmd";
          exit 0;
        }
        $script = $a;
      }
    }
    if ($script eq "") {
      print "k6 run without a script: $cmd";
      exit 0;
    }
    next;
  }

  if ($is_npm || $is_yarnpnpm) {
    # Flags belong to the package manager itself, wherever they appear before
    # the script name (npm -s run smoke, npm run --silent smoke, yarn -s smoke).
    while (@args && $args[0] =~ /^--?[A-Za-z]/) {
      shift @args;
    }
    if (($args[0] // "") eq "run" || ($args[0] // "") eq "run-script") {
      shift @args; # drop run/run-script
      # Anything AFTER the script name is passed through to k6 and must stay
      # empty; flags between run and the script name are manager flags.
      while (@args && $args[0] =~ /^--?[A-Za-z]/) {
        shift @args;
      }
    }
    my $sub = $args[0] // "";
    # Only k6-related scripts are restricted: `CI=1 npm test` or
    # `NODE_ENV=test npm run lint` are not k6 runs and stay allowed.
    my $k6_related = ($sub eq "smoke") || token_is_k6($sub) || script_uses_k6($sub);
    if (!$k6_related) {
      next;
    }
    # Env assignments in front of a k6 script would tune the run
    # (K6_VUS=500 npm run smoke, FOO=1 npm run smoke).
    if ($lead_env) {
      print "env assignments before $head are not allowed in an agent k6 run: $cmd";
      exit 0;
    }
    # The smoke script runs k6: any extra argument could smuggle --vus past the
    # hook (npm run --silent smoke -- --vus 500, yarn smoke --vus 500).
    if ($sub eq "smoke" && @args == 1) {
      next;
    }
    print "only \x27$head smoke\x27 with no extra arguments is allowed for agents, got: $cmd";
    exit 0;
  }
}
' "$CMD" "$PKG" 2>/dev/null)"

if [ -n "$REASON" ]; then
  deny "$REASON"
fi
exit 0
