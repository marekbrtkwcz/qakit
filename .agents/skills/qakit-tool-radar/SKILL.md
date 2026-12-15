---
name: qakit-tool-radar
description: On-demand maintenance workflow for qakit maintainers. Scans pinned versions of QA tools (Playwright, k6, Vitest, Biome, Pytest, Maestro, Appium, Pact, etc.) across presets and doctor.go, evaluates upstream release notes for QA usefulness and breaking changes, proposes concrete qakit updates, and applies approved changes behind full quality gates.
---

# qakit Tool Radar (On-Demand Tooling Polish)

Use this skill whenever the user asks to check for newer versions of QA tools used by `qakit`, audit whether presets/skills/doctor/audit rules should adopt new capabilities from upstream releases, or run a periodic maintenance sweep.

## Principles
- **Explicit network opt-in:** Offline commands (`status`, `doctor`, `upgrade`) remain strictly offline. Upstream registry checks run only when explicitly invoked via `qakit radar` (or `go run ./cmd/qakit radar` / `go run ./cmd/toolradar`).
- **Signal over noise:** Do not blindly bump everything. Focus on breaking changes, deprecations, and high-value QA capabilities (e.g. new flakiness flags, better diagnostics, faster runners, new static checks).
- **Approval Gate:** Present a concise, prioritized report first and wait for user approval before modifying presets, `doctor.go`, `audit` rules, or `SKILL.md` files (unless the user explicitly asked to apply updates immediately).

## Workflow

### Step 1 — Run the version & release scanner
Run the radar from the repository root:
```bash
go run ./cmd/qakit radar --presets --outdated-only --notes --markdown
```
(Or `qakit radar --presets --outdated-only --notes` when `qakit` is installed on `PATH`; `go run ./cmd/toolradar` remains available as a thin standalone wrapper.)
Useful flags:
- `--only web-e2e,k6` — restrict to specific presets, ecosystems (`js/ts`, `python`, `runtime`), or tool names.
- `--json` — machine-readable report for programmatic diffing.
- `--plain` — ASCII-only output without emoji.
- Set `GITHUB_TOKEN` (if available) to avoid GitHub API unauthenticated rate limits.

### Step 2 — Evaluate upstream capabilities & breaking changes
For every tool with a **major** bump, a notable **minor** bump, or an updated **runtime** release (`k6`, `maestro`, `appium`, `bun`, `golangci-lint`, `uv`, `allure`):
1. Read the release notes / changelog between the currently pinned version and `latest` (using the release URLs from Step 1 and web search if needed).
2. Check where the tool is referenced in `qakit`:
   - `assets/presets/*/files/` (manifests, configs like `playwright.config.ts`, `biome.json`, `tsconfig.json`, `pyproject.toml.tmpl`, scripts)
   - `assets/presets/*/skills/` and `assets/modules/*/skills/` (`SKILL.md` guidance)
   - `internal/doctor/doctor.go` (`MinVersion`, `VersionCommand`, `InstallHint`)
   - `internal/engine/audit/` (opportunity for a new anti-pattern rule or updating an existing one)
   - `internal/engine/verify/` (new CLI flags like `--fail-on-flaky-tests`)

### Step 3 — Classify and present the report
Group findings into four buckets:
- **🔴 Breaking / Deprecations:** Must be addressed before or during a version bump (config schema changes, removed flags, Node/Python floor changes).
- **🟢 High-Value QA Capabilities:** Upstream features worth adopting into `qakit` presets, `SKILL.md`, `doctor.go`, or `audit` rules (explain *why* it improves QA quality).
- **🟡 Routine Version Bumps:** Safe patch/minor bumps and preset version-drift cleanups (no behavioral changes).
- **⚪ Skip / Noise:** Releases with no meaningful impact on `qakit`.

Stop here and ask the user which items to apply (unless they already approved applying everything).

### Step 4 — Apply approved updates & verify
After approval:
1. Update the selected files (`assets/presets/`, `internal/doctor/`, `internal/engine/audit/`, `SKILL.md`, tests).
2. Keep shared packages (e.g. `tsx`, `@biomejs/biome`, `@clack/prompts`, `typescript`) aligned across all JS/TS presets to avoid version drift.
3. Run all repository quality gates from `AGENTS.md`:
   - `go vet ./...`
   - `golangci-lint run ./...`
   - `go test -count=2 ./...` (or targeted packages + `assets` tests)
   - `go build -o qakit.exe ./cmd/qakit` (smoke check `status --plain`, then delete the temporary binary — never commit compiled binaries).
