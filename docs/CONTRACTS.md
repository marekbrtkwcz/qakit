# `qakit` Stability Contracts (`v1.0.0` Baseline)

This document defines the public interfaces that `qakit` treats as stable contracts starting with `v1.0.0`. Breaking any contract below requires a major version bump.

## 1. CLI Exit Codes

Every `qakit` command uses explicit, deterministic exit codes:

| Exit Code | Constant | Meaning |
| :--- | :--- | :--- |
| `0` | — | Success / clean state (no drift, all gates green, overlay up to date). |
| `1` | — | Runtime, I/O, validation, or usage error. |
| `2` | `ExitCodeDrift` | Drift detected by `qakit status`, outdated overlay pin detected by `qakit overlay status --check`, version mismatch detected by `qakit upgrade --check`, unwaived/invalid/expired findings detected by `qakit audit`, or uncovered scenarios detected by `qakit trace`. |
| `3` | `ExitCodeConflicts` | `qakit init`, `qakit sync`, `qakit add`, `qakit remove`, `qakit overlay update`, or `qakit uninstall` skipped one or more modified managed files (re-run with `--force` to overwrite/remove). |
| `4` | `ExitCodeVerifyFailed` | One or more verification gate runs failed or timed out in `qakit verify`. |
| `130` | `ExitCodeVerifyCancelled` | `qakit verify` was cancelled by `SIGINT` / `SIGTERM` before completion. |

**Recursive mode (`--recursive` on `status`, `audit`, `verify`, `check`, `sync`, `init`, `diff`, `report`):** the exit code is the worst result across the root and every workspace using the codes above. A workspace that fails with an error (for example an unreadable `.qakit.json` or an unknown preset) makes the run exit `1`; it is never reported as a conflict (`3`). Exit codes are identical with and without `--json`. Two exceptions exit clean (`0`) exactly like their single-repository counterparts: `diff --recursive` (the entries themselves are the report) and `report --recursive` (a workspace without recorded history reports `exists=false`, not an error).

All human-facing commands support `--plain` (ASCII-only, no emoji/color; also automatic when stdout is not a terminal), `--json` (machine-readable stdout), and the `NO_COLOR` environment variable (`qakit mcp` speaks JSON-RPC over stdio and ignores formatting flags). Interactive TUI mode activates only in a TTY with zero flags.

## 2. Manifest Contract (`.qakit.json`, `schemaVersion: 1–2`)

```json
{
  "schemaVersion": 2,
  "qakitVersion": "1.7.0",
  "preset": "ai-overlay",
  "modules": ["bug-triage"],
  "adapters": ["agy", "aider", "claude", "cline", "codex", "copilot", "cursor", "gemini", "opencode", "vibe", "windsurf", "zed"],
  "overlay": "https://github.com/acme/qa-overlay.git#main",
  "overlay_commit": "<40-char-sha-fallback>",
  "verify": {
    "gates": [
      { "name": "vet", "command": ["go", "vet", "./..."] },
      { "name": "tests", "command": ["go", "test", "-count=1", "./..."], "paths": ["internal/"] }
    ]
  },
  "files": {
    "AGENTS.md": { "sha256": "<hex>", "managed": false },
    ".agents/skills/qa-quality-gates/SKILL.md": { "sha256": "<hex>", "managed": true }
  }
}
```

### Manifest Invariants
- **`schemaVersion: 2`** adds the optional `"extends"` field; schema 1 manifests keep loading unchanged, and `"extends"` on a schema 1 manifest is refused loudly (an older binary would silently ignore the field and run without the inherited gates).
- **Monorepo inheritance (`"extends"`, schema 2):** a workspace manifest points at a **strict ancestor** directory holding a `.qakit.json` (`".."` for the monorepo root). Merge semantics: the workspace's own `verify.gates` win; with none of its own it inherits the nearest ancestor's verify block (chains allowed, every link must stay an ancestor; a chain longer than 16 links is an error, never a truncation). `audit.exclude` is the **union** of every chain member's entries, deduplicated. An ancestor's entry is anchored at the directory that declares it: a single-segment entry (`node_modules`, `*.gen.go`) matches names at any depth, a multi-segment one is rebased onto the workspace (`api/gen` → `gen` for `api`, `packages/*` → `*` for `packages/api`) or dropped when it points elsewhere in the monorepo. `modules`, `adapters`, and rendered files stay per-workspace on purpose: `qakit add`/`remove` mutate the workspace manifest, and inherited lists would make those writes ambiguous. Provenance is explicit: `qakit status --json` reports an `inheritance` block (`chain`, `verifyFrom`, `auditFrom`), `qakit verify --json` reports `gatesFrom`, and MCP's `qakit_verify` applies the same committed-at-HEAD gate check to the manifest the gates were inherited from. Both `extends` and `workspaces` are preserved by `sync`.
- **`managed: false` files** (such as `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, `docs/test-plans/TEMPLATE.md`, `docs/bug-reports/TEMPLATE.md`, and starter tests) are seeded once if missing and **never** overwritten by `init` or `sync` — even with `--force` — nor recreated if intentionally deleted.
- **Line-ending normalization:** SHA-256 digests normalize CRLF to LF so Windows checkouts never produce false drift.
- **`overlayRequireSigned` (optional, default `false`):** when `true`, every remote overlay commit must pass `git verify-commit` before use (fresh fetch and cache hit). Hand-edited policy, preserved by `sync`.
- **Audit baseline (`.qakit.audit-baseline.json`, `schemaVersion: 1`):** optional file of `{path, rule, snippet, count}` entries accepted as existing debt; applied automatically by `qakit audit` / `qakit_audit` when present. Matching ignores line numbers and whitespace.
- **Gate `paths` (optional):** slash-separated relative globs (a trailing `/` scopes a whole directory) validated by `qakit verify` — absolute paths, `..`, and backslashes are rejected. A gate with `paths` runs under `verify --since <rev>` (alias `--changed`) only when a file changed relative to the revision matches; a gate without `paths` always runs. `--since` resolves changes with `git diff` (committed + uncommitted, not untracked), matches paths relative to the workspace (git reports repository-root-relative paths), and errors loudly outside a Git repository or on an unknown revision. One name across commands: `--since` is canonical everywhere; verify additionally accepts `--changed` as an alias, and passing both is an error.
- **`verify --recursive --since <rev>`:** the change set is resolved once at the root and each changed file belongs to its **deepest** workspace (the root owns files no workspace covers). A workspace runs only when it owns a changed file or a manifest on its `extends` chain owns one — a root change reaches every workspace extending the root, a change inside one workspace never wakes another, and with no changes at all every workspace is skipped. Skipped workspaces are reported explicitly (`"skipped": true` plus a note in JSON, a `-> skipped:` line in plain output) and never fail the aggregate; nothing is ever silently dropped.
- **`qakit check --since <rev>` scopes two stages:** the audit (and ratchet base) only looks at changes since the ref, and the verify stage applies the same `paths` selection (`Gates`, `ShardIndex`/`ShardCount`, and `ChangedBase` flow to `Verify` exactly like the standalone flags). `--gate`/`--tags`/`--shard`/`--junit` reach the verify stage; `--trace` / `--trace-strict` opt in the plan-to-test traceability stage; `--record` refuses to combine with any verify-narrowing flag (`--since`, `--shard`, `--gate`, `--tags`) because a partial verify run must not enter the trend history. The same flags exist on MCP `qakit_check` (`tags` included). In the verify engine, `--tags` selection is applied before `--shard`/`--changed`, so the unknown-tag check always sees the full resolved gate list. In `--recursive` mode, `--sarif` and `--junit` write aggregated monorepo reports with workspace-prefixed paths and gate names (also supported by `audit --recursive --sarif` and `verify --recursive --junit/--sarif`).
- **`verify --shard i/n` (CLI-only):** the positional split of the resolved gate list — shard i runs the gates at positions `(index mod n) == i-1`, so the union of shards 1..n is the full list with every gate on exactly one shard. The result reports `shard` and `skippedGates`, `--shard`/`--since` never record into `.qakit/history.jsonl`, and both refuse to combine with `--gate` (double narrowing) or `--record` (a partial run must not enter the trend history). Not exposed over MCP.
- **`report --junit <paths> --allure <dir>` (CLI-only):** exports Allure 2 result files (`<uuid>-result.json`, one per unique `classname > name` test case) into `<dir>` from the JUnit XML input — the interchange format `allure serve`/`allure generate` renders as HTML. A case that both passed and failed across the input runs exports as `failed` with `statusDetails.flaky=true` and a `flaky` label; `historyId` is the md5 of the full name (Allure convention) and `uuid` is a content-derived sha256, so re-exports are deterministic and never duplicate. `--allure` without `--junit` is an error; the export is reported as `allure: {dir, results}` in the JSON result. Not exposed over MCP (it writes files).
- **`report.pyramid` thresholds (optional):** `"report": {"pyramid": {"minUnitPct": 50, "maxE2ePct": 10}}` in `.qakit.json` replaces the built-in inverted-pyramid rule of `report --pyramid` (which fires when e2e cases outnumber unit cases with at least 5 e2e cases). With a config present, each set percentage is checked against the layer's share of all test cases and every violation is reported in `warning` (`invertedPyramid: true`); the applied config is echoed as `thresholds` in the JSON summary. Percentages outside 0-100 are a hard error. Works identically over MCP `qakit_report` with `pyramid: true`.
- **Gate `tags` (optional) + `verify --tags a,b`:** a `"tags"` array on a verify gate labels it (single words, no commas/whitespace, matched case-insensitively). `--tags` runs every untagged gate (infrastructure such as lint/typecheck) plus the tagged gates whose tags intersect the request; the result reports `tags` and `skippedGates`. A requested tag matching no gate is an error listing the available tags (a typo must never silently run only the untagged gates), and a repository with no tagged gates at all refuses the selection. `--tags` composes with `--shard`/`--since` but refuses to combine with `--gate` or `--record`, never records into `.qakit/history.jsonl`, and is exposed over MCP as the `tags` array of `qakit_verify`.
- **`report --summary <path>` / `--github-summary`:** render the local trend summary (pass rate, flaky/failed/quarantined gates, waivers, recent runs) as GitHub-Flavored Markdown — the same CI step-summary surface `qakit check` has. Mutually exclusive with `--recursive`; a repository without history renders an explicit "no local history" section instead of an error, so a CI job can attach the summary unconditionally.
- **Cross-file audit rules:** `duplicate-test` reports a test name (JS `test/it/describe` title, Python `def test_*`, Go `func Test*`) occurring in more than one file, one finding per occurrence; `missing-timeout` reports a Playwright spec (imports `@playwright/test`, calls `test(...)`) that has no `setTimeout`/`timeout:` anywhere unless some `playwright.config.*` sets a global `timeout:`. Both are computed after the file walk, honor adjacent `qakit-waiver`/`qakit-optin` comments exactly like per-line rules, respect `audit.disable` and `--since` (filtered per finding path/line), and are listed in SARIF/`qakit explain`.
- **`qakit gen test <path>`:** generates one test file following the active preset's conventions (web-e2e, api-only, vitest, python-pytest, go-api). The path must be relative, stay inside the repository, and match the preset's test suffix (`.spec.ts`/`.test.ts`, `test_*.py`, `*_test.go`); the test title derives from the file name unless `--name` is given. With the `ci-diagnostics` module attached (and its helper file present), web-e2e/api-only/python templates import the deterministic correlation-header helper. The file is user code — never added to `.qakit.json` `files`. An existing target is refused with exit code 3 unless `--force`; `--dry-run` renders without writing. Other presets are an error. Also exposed over MCP as `qakit_gen` (`kind`, `path`, optional `name`/`force`/`dry_run`); over MCP an existing target without `force` is a tool error with the same wording as the CLI.
- **`doctor --env` placeholders:** a variable whose value is an obvious placeholder (`changeme`, `xxx`, `TODO`/`FIXME` fragments, `your-*`/`my-*` tokens, `<...>` example tokens, known words like `dummy`/`example`/`placeholder`) is reported as `missing` with `placeholder: true` in JSON — never as set, and the value itself is never printed.
- **`audit.exclude` & `audit.disable` (optional):** `audit.exclude` lists relative paths, directory names, or globs excluded by `qakit audit` / `qakit_audit` in addition to CLI `--exclude` flags; `audit.disable` selectively turns off named audit rules (refusing `ratchet-regression` and unknown names, and guarded by `--ratchet` so adding a disabled rule fails as a regression). Both are inherited via `extends` and preserved by `sync`.
- **Paths stay inside the repository:** every managed path must be relative and local (no `..`, no absolute paths), and `init`/`sync`/`add`/`remove`/`uninstall`/`status`/`diff` refuse to follow a symbolic link at any component below the target directory (the target directory itself may be a symlink). A symlinked `.claude/` or managed file fails with an error instead of reading, writing, or deleting files outside the repository.
- **`workspaces` (optional, root manifest only):** list of globs relative to the repository root (e.g. `["services/*", "packages/*"]`) naming monorepo workspaces, each with its own `.qakit.json`. Absolute paths and `..` are rejected when the manifest loads. A glob match is used only when it stays inside the root and **no path component below the root is a symbolic link**; matches through a symlink are skipped. Empty or absent: `--recursive` commands other than `init` auto-discover manifests up to 3 levels deep. Preserved by `sync`.
- **Flaky-gate quarantine (`.qakit.quarantine.json`, `schemaVersion: 1`):** optional `{"entries": [{gate, owner, expires, reason}]}` next to `.qakit.json`. Every field is required, gate names are unique, and `expires` is a `YYYY-MM-DD` UTC date at most **30 days** after the current date (`verify.MaxQuarantineDays`); a violation fails `qakit verify`. Active entries make the gate's failures non-blocking (`quarantinedGates`); expired entries fail the run (`expiredQuarantine`). `qakit audit --ratchet` reports a `ratchet-regression` when entries are added (a file missing at the base counts as empty) or an existing entry's `expires` moves later. `qakit quarantine list|add|remove|prune` is the supported writer: it applies the same structural rules plus a past-date check, a duplicate-gate check, and a warning when the gate name matches nothing `qakit verify` would run; the mutating subcommands refuse to run without a terminal unless `--yes` is passed, removing or pruning the last entry deletes the file, and the command is never exposed over MCP.
- **Downgrade guard:** An older `qakit` binary refuses to reconcile a manifest written by a newer release unless `--force` is passed. Developer builds (`dev`) bypass the guard.

## 3. Overlay Lockfile Contract (`.qakit.overlay.lock`, `schemaVersion: 1`)

```json
{
  "schemaVersion": 1,
  "overlay": {
    "source": "https://github.com/acme/qa-overlay.git#main",
    "commit": "<40-char-lowercase-hex-sha>",
    "resolvedAt": "2026-12-12T15:00:00Z"
  }
}
```

- When present, `.qakit.overlay.lock` is authoritative over `overlay_commit` in `.qakit.json`.
- A corrupt or invalid lockfile is always surfaced as an error rather than silently falling back to branch `HEAD`.

## 4. MCP Server Contract (`qakit mcp`)

- **Transport:** JSON-RPC 2.0 over `stdio` (newline-delimited), supporting both `2026-07-28` (`server/discover`) and `2025-03-26` (`initialize`) protocol handshakes, concurrent dispatch, `notifications/progress`, and `notifications/cancelled`.
- **Network policy:** MCP tool calls **never** perform unapproved network fetches of remote Git overlays (remote cache misses are denied; `qakit_overlay_status` is strictly offline).
- **Read-only tools (`readOnlyHint: true`):** `qakit_doctor`, `qakit_list`, `qakit_status`, `qakit_diff`, `qakit_audit`, `qakit_explain`, `qakit_overlay_status`, `qakit_report` (local run-history trends, gate duration drift, optional JUnit XML flaky-case analysis via `junitPaths`, and static test-pyramid summary via `pyramid`; strictly offline, never records), `qakit_trace` (plan-to-test traceability for `CP-*`/`NB-*`/`SD-*` scenarios).
- **Execution tools (`readOnlyHint: false`, `destructiveHint: false`):** `qakit_verify`, `qakit_check`. Custom `verify.gates` are arbitrary commands, so over MCP they run **only if identical to the `.qakit.json` committed at `HEAD`**; uncommitted or edited gates (or a directory outside Git) return a tool error before any gate starts. Likewise, `.qakit.quarantine.json` entries are honored over MCP only if each one is identical to an entry committed at `HEAD` (removing entries is always allowed); otherwise the call fails with a tool error, so an agent cannot quarantine a failing gate on its own. Preset default gates are unaffected, and the CLI (`qakit verify` / `qakit check`) is not restricted. Managing the quarantine file itself is CLI-only: no MCP tool creates, edits, or removes entries.
- **Mutating tools (`destructiveHint: true`):** `qakit_init`, `qakit_sync`, `qakit_add`, `qakit_remove`, `qakit_doctor_fix` (sets `core.hooksPath=.githooks` when `git-hooks` is attached and adds missing `AGENTS.md` references to `CLAUDE.md`/`GEMINI.md`/`.github/copilot-instructions.md`; requires `.qakit.json`). `qakit uninstall` is intentionally CLI-only (not exposed over MCP so an agent cannot remove QA guardrails from a repository).
- **No recursive mode over MCP:** `--recursive` is CLI-only. MCP tools act on the single `dir` they are given; agents call them once per workspace.
- **`qakit_overlay_status` without an overlay:** a normal result `{"dir": ..., "configured": false}` (never a tool error); with an overlay the result includes `"configured": true`.
- **Resources (`qakit://`):** `qakit://skills/<name>`, `qakit://agents/<name>`, `qakit://presets/<name>/AGENTS.md`, `qakit://modules/<name>`. `resources/templates/list` returns an empty list (no templated resources).
