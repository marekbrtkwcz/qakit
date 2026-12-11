---
name: hooks
description: Claude Code and GitHub Copilot hooks enforcing deterministic QA gates — a PreToolUse/preToolUse kill switch blocking heavy k6 profiles and a Stop/sessionEnd hook running the preset's lint and test gates.
---

Generates `.claude/settings.json` (only when the file does not exist yet; merge the
`hooks` block manually if it does), managed `.github/hooks/qakit.json` for GitHub
Copilot (`preToolUse` + `sessionEnd`), and managed scripts under `.claude/hooks/`:

- `block-heavy-k6.sh` (PreToolUse; matcher `Bash|PowerShell|mcp__k6__.*`): an
  allowlist, not a blocklist — only the `tool_input.command` field is inspected,
  and only smoke runs pass: `npm run smoke` or `k6 run [-e PROFILE=smoke]
  <script>` with no extra flags, env assignments, or stages (a bare
  `k6 run <script>` is fine: `k6/profiles.ts` defaults to smoke and blocks
  heavier profiles itself). Any other `npm run <script>` is checked against
  `package.json` and blocked if the script invokes k6. k6 MCP tool calls (no
  command field) are blocked for agents. The only override is
  `QAKIT_HEAVY_OK=1` in the user's environment — setting it inside the command
  is itself blocked, so an agent cannot self-authorize. Because only the
  command field is read, a cwd named `k6-lab` or `docker run grafana/k6 ...`
  neither triggers nor bypasses the hook.
- `qa-gates.sh` (Stop): runs the active preset's gates (typecheck + tests for
  Node presets, `go vet` + `go test -count=1` for `go-api`, `ruff` + `mypy` +
  `pytest` for `python-pytest`) and blocks Claude
  from finishing when they fail. Set `QAKIT_HOOK_GATES=0` to disable temporarily.
  For `ai-overlay`, the hook runs custom `verify.gates` and blocks (exit 2) when
  `qakit` is not on `PATH`: configured gates that cannot run must never read as
  green. When Claude Code reports `stop_hook_active`, the hook allows the stop instead
  of blocking in a loop (at most one block per response). When the working tree
  is unchanged since the last green run, gates are skipped so the full suite is
  not re-run after every response. The skip signature hashes HEAD, `git diff
  HEAD`, and the contents of untracked files — file names alone would miss an
  edit inside an already-modified file. The signature state
  (`.claude/hooks/.qa-gates-state`) is local runtime data, gitignored via the
  managed `.claude/hooks/.gitignore`.

Restrictions are enforced by hooks, never by prompt request alone. Scripts are
managed files updated by `qakit sync`; the settings block is repository-owned.
If a custom `.claude/settings.json` drops the qakit entries, `qakit init`/`sync`
warn precisely which hook is missing.
