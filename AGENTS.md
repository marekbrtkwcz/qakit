# AGENTS.md (Project Overlay)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **CoreBundle (`assets/`):** Neutral embedded QA skills (`SKILL.md`), pipeline agent roles (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, plus core read-only roles `qa-flaky-hunter` and `qa-test-gap`, and attachable roles such as `qa-triage` from `bug-triage` and `qa-ux-auditor` from `ux-wcag`), preset templates, and attachable modules compiled into the binary via `//go:embed`.
- **Adapter (`internal/adapter/`):** Thin translator mapping `CoreBundle` into client-specific file layouts (`agy`, `aider`, `claude`, `cline`, `codex`, `copilot`, `cursor`, `gemini`, `opencode`, `vibe`, `windsurf`, `zed`). Shared paths (`AGENTS.md`, `.agents/skills/`) are deduplicated.
- **Manifest (`.qakit.json`):** Per-repo state file storing `schemaVersion`, `qakitVersion`, `preset`, `modules`, `adapters`, `overlay`/`overlay_commit`, optional `verify` config, and per-file SHA-256 digests plus `managed` flag.
- **Overlay Lockfile (`.qakit.overlay.lock`, `internal/lockfile/`):** Pins remote Git team overlays to an exact commit SHA so `status`, `diff`, `sync`, and hooks resolve offline deterministically.
- **Local Overlay (`AGENTS.md`):** Marked `managed: false`; seeded once if missing and **never** overwritten by `init` or `sync` (even with `--force`).
- **Drift (`qakit status`):** Difference between disk state, `.qakit.json` digests, and current embedded assets (`ok`, `modified`, `outdated`, `missing`).

## 2. Verification Commands (Quality Gates)
- **Vet / Static check:** `go vet ./...`
- **Lint:** `golangci-lint run ./...` (config: `.golangci.yml`, schema v2)
- **Vulnerability check:** `govulncheck ./...` (or `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`)
- **Module tidiness:** `go mod tidy && git diff --exit-code go.mod go.sum`
- **Test (single run):** `go test ./...`
- **Test (green twice in a row):** `go test -race -count=2 ./...` (on Windows without CGO/gcc: `go test -count=2 ./...`)
- **Build & smoke check:** `go build -o qakit ./cmd/qakit && ./qakit status --plain`

## 3. Environment & Auth Notes
- No external services, credentials, or network access are required for unit tests; all filesystem tests must use `t.TempDir()` and `t.Cleanup(...)`.
- Never commit compiled binaries (`qakit`, `qakit.exe`) or real secrets.

## 4. Architecture Conventions
- **CLI layer (`internal/cli/`):** Cobra commands (`add`, `audit`, `check`, `diff`, `doctor`, `explain`, `gen`, `init`, `list`, `mcp`, `mutation`, `overlay`, `quarantine`, `radar`, `remove`, `report`, `status`, `sync`, `trace`, `uninstall`, `upgrade`, `verify`, `watch`) remain flag-first; interactive TUI (`huh`) activates only in a TTY with zero flags (ignoring persistent `--plain`/`--yes`). Every command supports `--plain`, `--json`, and `NO_COLOR`.
- **Engine layer (`internal/engine/`):** Pure business logic (`Add`, `Audit`, `Check`, `Detect`, `Diff`, `ExplainAuditRule`, `Init`, `List`, `OverlayInit`, `OverlayStatus`, `OverlayUpdate`, `Remove`, `Report`, `Sync`, `Status`, `Trace`, `Uninstall`, `Verify`) decoupled from CLI output and reused directly by `internal/mcp/`. Independent subsystems live in focused subpackages (`internal/engine/audit`, `internal/engine/dirlock`, `internal/engine/overlay`, `internal/engine/verify`) exposed through thin facades in `internal/engine`.
- **Tests:** Co-located `*_test.go` files using `t.TempDir()` for isolation; avoid touching the real workspace directory during tests.

## 5. Known Legacy Exceptions
- *(None — external team overlays and custom `verify.gates` are supported as of `v0.5.0`.)*
