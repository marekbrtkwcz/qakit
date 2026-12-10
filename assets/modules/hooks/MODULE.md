---
name: hooks
description: Claude Code hooks enforcing deterministic QA gates — a PreToolUse kill switch blocking heavy k6 profiles and a Stop hook running the preset's lint and test gates.
---

Generates `.claude/settings.json` (only when the file does not exist yet; merge the
`hooks` block manually if it does) plus managed scripts under `.claude/hooks/`:

- `block-heavy-k6.sh` (PreToolUse, Bash): blocks `k6` invocations with
  `PROFILE=load|stress|spike|soak` unless `QAKIT_HEAVY_OK=1` is present in the
  command — the same kill switch as `k6/profiles.ts`, enforced before the run.
- `qa-gates.sh` (Stop): runs the active preset's gates (typecheck + tests for
  Node presets, `go vet` + `go test` for `go-api`) and blocks Claude from
  finishing when they fail. Set `QAKIT_HOOK_GATES=0` to disable temporarily.

Restrictions are enforced by hooks, never by prompt request alone. Scripts are
managed files updated by `qakit sync`; the settings block is repository-owned.
