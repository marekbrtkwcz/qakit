---
name: hooks
description: Claude Code hooks enforcing deterministic QA gates — a PreToolUse kill switch blocking heavy k6 profiles and a Stop hook running the preset's lint and test gates.
---

Generates `.claude/settings.json` (only when the file does not exist yet; merge the
`hooks` block manually if it does) plus managed scripts under `.claude/hooks/`:

- `block-heavy-k6.sh` (PreToolUse; matcher `Bash|PowerShell|mcp__k6__.*`): blocks
  `k6` invocations with heavy profiles (`PROFILE=load|stress|spike|soak` in any
  casing or quoting, including JSON `"profile": "load"` from k6 MCP tools),
  explicit `--vus` above 10, or `--duration` above 10 minutes. The only
  override is `QAKIT_HEAVY_OK=1` in the user's environment — setting it inside
  the command is itself blocked, so an agent cannot self-authorize.
- `qa-gates.sh` (Stop): runs the active preset's gates (typecheck + tests for
  Node presets, `go vet` + `go test -count=1` for `go-api`) and blocks Claude
  from finishing when they fail. Set `QAKIT_HOOK_GATES=0` to disable temporarily.
  When Claude Code reports `stop_hook_active`, the hook allows the stop instead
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
