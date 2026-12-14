---
name: git-hooks
description: Client-agnostic Git hooks (.githooks/pre-commit and .githooks/pre-push) enforcing qakit status, secret hygiene, and qakit verify across all AI clients (agy, aider, claude, cline, codex, copilot, cursor, gemini, opencode, vibe, windsurf, zed).
---

Generates managed Git hook scripts under `.githooks/`:

- `.githooks/pre-commit`: scans staged additions for common live secret patterns
  (AWS keys, GitHub PATs, private keys) and runs `qakit status --plain`.
- `.githooks/pre-push`: runs `qakit audit --plain` (silent skips and expired
  waivers; opt out with `QAKIT_AUDIT=0`) followed by `qakit verify --plain`
  (two consecutive green runs of the repository's quality gates) before pushing
  to a remote.

Both hooks fail closed: when `.qakit.json` is present but `qakit` is not on
`PATH`, the commit/push is blocked with install instructions instead of quietly
passing. A gate that cannot run is a broken install, never a green result.

Enable once per clone with:

```bash
git config core.hooksPath .githooks
```

Set `QAKIT_GIT_HOOKS=0` to bypass temporarily in an emergency. AI agents must
never pass `--no-verify` or set `QAKIT_GIT_HOOKS=0`.
