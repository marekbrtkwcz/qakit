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
set -uf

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
  # No command field (e.g. an MCP tool call): k6 MCP tools that execute runs are
  # for humans/CI; read-only tools (docs search, help, listings) stay allowed.
  case "$INPUT" in
  *mcp__k6__* | *mcp_k6_* | *'"tool_name":"k6'* | *'"tool_name": "k6'*)
    TNAME="$(printf '%s' "$INPUT" | perl -0777 -ne 'if (/mcp[_]{1,2}k6[_]{1,2}([A-Za-z0-9_]+)/i) { print lc $1 }' 2>/dev/null)"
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

# Parse CMD into shell segments (split on unquoted &&, ||, ;, |, &, newline)
# and validate every segment against the allowlist (prevents bypasses via
# `cd . && k6 run --vus 500`, `env K6_VUS=500 k6 ...`, `npx k6 ...`,
# `bash -c "k6 ..."`, or `npm run smoke -- --vus 500`, while properly unquoting
# legal invocations like `k6 run -e "PROFILE=smoke" script.ts`).
PKG="${CLAUDE_PROJECT_DIR:-.}/package.json"
REASON="$(perl -e '
use strict;
use warnings;

my ($cmd, $pkg) = @ARGV;

sub npm_script_uses_k6 {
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

sub mentions_k6 {
  my ($t) = @_;
  return 0 unless defined $t;
  return 1 if $t =~ /^K6_[A-Za-z0-9_]*/i;
  # A bare or path-suffixed k6 binary token (k6, k6.exe, ./k6, /usr/bin/k6).
  return 1 if $t =~ m{^(?:.*[/\\])?k6(?:\.exe)?$}i;
  # k6 inside a quoted string of another command: the quoted text is a single
  # token containing whitespace (e.g. bash -c "k6 run --vus 500 x.ts").
  return 1 if $t =~ /\s/ && $t =~ /(?:^|[^A-Za-z0-9])k6(?:[^A-Za-z0-9]|$)/i;
  return 0;
}

for my $seg (@segments) {
  my @args = @$seg;

  # Fail closed: any segment that references k6 — the binary, a K6_* env var,
  # or k6 inside a quoted string of another command — must match the strict
  # allowlist below. Wrappers (sudo, time, pnpm exec, bash -c, ...) therefore
  # cannot smuggle a heavy run past the hook.
  # Strip leading VAR=val assignments and `env` wrappers BEFORE detecting k6:
  # a k6 reference hiding behind them (K6_VUS=500 npm run smoke,
  # PROFILE=load npm run smoke) must still be caught.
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

  # Container runtimes are out of scope for this hook: an image reference
  # like grafana/k6 in `docker run grafana/k6 ...` must not trigger it.
  my $seg_head = $args[0] // "";
  if ($seg_head =~ m{(?:^|[/\\])(?:docker|podman|nerdctl)(?:\.exe)?$}i) {
    next;
  }

  my $mentions = grep { mentions_k6($_) } @args;
  my $is_npm_run = (@args && $args[0] =~ m{(?:^|[/\\])npm(?:\.cmd)?$}i && ($args[1] // "") =~ /^(run|run-script)$/);
  # The smoke script runs k6, so any npm-run-smoke invocation is k6-related
  # even without a package.json to inspect (extra args could smuggle --vus).
  if (!$mentions && $is_npm_run && ($args[2] // "") eq "smoke") {
    $mentions = 1;
  }
  if (!$mentions && $is_npm_run && npm_script_uses_k6($args[2] // "")) {
    $mentions = 1;
  }
  next unless $mentions;
  next unless @args;

  my $first = shift @args;

  if ($first =~ m{(?:^|[/\\])k6(?:\.exe)?$}i) {
    if ($lead_env) {
      print "env assignments before k6 are not allowed in an agent run: $cmd";
      exit 0;
    }
    my $sub = shift @args;
    if (!defined($sub) || $sub ne "run") {
      print "only \x27k6 run\x27 is allowed for agents, got: $cmd";
      exit 0;
    }
    my $script = "";
    while (@args) {
      my $a = shift @args;
      if ($a eq "-e" || $a eq "--env") {
        my $val = shift @args;
        if (!defined($val) || $val ne "PROFILE=smoke") {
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

  if ($first =~ m{(?:^|[/\\])npm(?:\.cmd)?$}i) {
    # Fail closed: env assignments before npm (K6_VUS=500 npm run smoke,
    # PROFILE=load npm run smoke) would tune the smoke script, so they are
    # not allowed just like they are not allowed before k6 itself.
    if ($lead_env) {
      print "env assignments before npm are not allowed in an agent run: $cmd";
      exit 0;
    }
    my $sub = $args[0] // "";
    my $sname = $args[1] // "";
    if (($sub eq "run" || $sub eq "run-script") && $sname eq "smoke" && @args == 2) {
      next;
    }
    print "only \x27npm run smoke\x27 with no extra arguments is allowed for agents, got: $cmd";
    exit 0;
  }

  # Any other segment that mentions k6 (sudo k6, time k6, pnpm exec k6,
  # export K6_VUS=500, bash -c "k6 ...", npx k6 ...) fails closed.
  print "k6-related command not in the allowed form (wrappers and env assignments are not permitted): $cmd";
  exit 0;
}
' "$CMD" "$PKG" 2>/dev/null)"

if [ -n "$REASON" ]; then
  deny "$REASON"
fi
exit 0
