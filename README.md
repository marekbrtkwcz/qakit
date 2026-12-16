# 🧪 qakit

Portable QA engineering process, skills, domain presets, and AI client adapters packaged as a single Go binary (`//go:embed`).

## 📦 Presets

| Preset | Description |
| :--- | :--- |
| `ai-overlay` | Portable QA skills (`qa-pipeline`, `qa-quality-gates`, `qa-workflow-routing`), 6 core roles (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, `qa-flaky-hunter`, `qa-test-gap`), `docs/test-plans/TEMPLATE.md`, and local `AGENTS.md` overlay. |
| `web-e2e` | Playwright + TypeScript + Zod + Biome scaffold (3-layer API client, Page Objects, API `storageState` setup, `pageerror`/5xx fixture, `qa-web-e2e` skill). |
| `web-scraping` | Ethical, deterministic data extraction scaffold (`cheerio` + Playwright + Zod + Biome, `robots.txt` compliance guard, rate limiting, offline HTML fixture tests, `qa-web-scraping` skill). |
| `mobile-e2e` | Appium/WebdriverIO + Maestro mobile E2E scaffold (Screen Objects with accessibility-id locators, `wdio.conf.ts` from env, Maestro YAML flows in `flows/`, device-free `npm run smoke` in CI, `qa-mobile-e2e` skill). |
| `perf-k6` | Grafana k6 + TypeScript + Biome scenario with switchable profiles (`smoke`/`load`/`stress`/`spike`/`soak`), `SharedArray`, `setup`/`teardown`, `handleSummary` baseline check, and `qa-perf-k6` skill. |
| `api-only` | Lightweight Node.js + TypeScript + Zod + Biome API & contract testing scaffold (RFC 7807 errors, OpenAPI drift check, `qa-api-testing` skill). |
| `go-api` | Go Web API + `net/http/httptest` contract testing scaffold (`qa-go-api` skill, strict JSON decoding, `t.Context()`, fuzz + benchmark targets, `go vet` + `golangci-lint` + `go test -race -count=2` gates). |
| `python-pytest` | Python 3.11+ `pytest` + `ruff` + `mypy` (strict) + `httpx` API & contract testing scaffold (`qa-python-pytest` skill, `httpx.MockTransport` sync + async (`anyio`), shared `conftest.py` fixtures, `pytest-cov` with `fail_under = 85`, `ruff check .` + `mypy src tests` + `pytest -q` gates run through `uv run`, `poetry run`, or `.venv` when the project uses one). |
| `vitest` | Vitest + TypeScript + Biome unit & integration testing scaffold (`qa-vitest` skill, deterministic isolation, `test.each` boundary starter). |
| `pact` | Consumer-Driven Contract Testing scaffold with Pact V3 + Vitest (`qa-pact` skill, consumer contract test + `PROVIDER_BASE_URL` provider verifier). |
| `llm-evals` | Prompt, agent & RAG evaluation suite (`qa-llm-evals` skill, JSONL golden datasets, Tier-1 deterministic graders, provider adapters for OpenAI-compatible/Anthropic/target endpoints, explicit pass-rate & mean-score thresholds, and a JSON + Markdown report). |
| `qa-tooling` | Internal QA CLI & test-harness scaffold (`qa-qa-tooling` skill, pure Zod-validated core, flag-first `--json` CLI testable in-process with explicit exit codes). |
| `java-junit` | Java 17+ JUnit 5 + REST Assured contract testing scaffold (Maven `pom.xml`, deterministic in-process stub server, `qa-java-junit` skill; Gradle alternative documented in the skill). |
| `java-playwright` | Java 17+ JUnit 5 + Playwright Java E2E scaffold (Page Objects, `BrowserContext` isolation, deterministic in-process stub page, `qa-java-playwright` skill; Gradle alternative documented in the skill). |
| `dotnet-playwright` | .NET 8 xUnit + Playwright .NET E2E scaffold (Page Objects, deterministic in-process stub page, `qa-dotnet-playwright` skill). |
| `python-playwright` | Python 3.11+ `pytest` + `pytest-playwright` E2E scaffold (`ruff` + `mypy` + `pytest` gates, deterministic stub page, `qa-python-playwright` skill). |

Node presets ship `"allowScripts": { "esbuild": true }` in their `package.json`: npm 12 blocks install scripts unless allowlisted, and `tsx`/`vitest` pull in esbuild (its postinstall only places the platform binary). Without the field every `npm install` prints a warning on npm 12+.

## 🧩 Attachable Modules (`qakit add`)

| Module | Compatible Presets | What It Adds |
| :--- | :--- | :--- |
| `ux-wcag` | `ai-overlay`, `web-e2e` | `qa-ux-wcag` skill (WCAG 2.2 AA), `qa-ux-auditor` heuristic role, and Playwright + `@axe-core/playwright` starter tests (reflow 320px, forced-colors). |
| `bug-bash` | All presets | `qa-bug-bash` exploratory QA & feature-map skill ("interview the repo", branch-scoped charters, failing-test proof bar) and unmanaged `docs/features/TEMPLATE.md`. |
| `bug-triage` | All presets | `qa-bug-triage` skill, read-only `qa-triage` root-cause analyst role (`disallowedTools: Edit, Write` — enforced by tooling in `claude`, `copilot`, `cursor`, `opencode`, and `vibe`, and as a prompt rule in the skill-only adapters: `agy`, `aider`, `cline`, `codex`, `gemini`, `windsurf`, `zed`), and unmanaged `docs/bug-reports/TEMPLATE.md` RCA template. |
| `security-reg` | `ai-overlay`, `api-only`, `go-api`, `llm-evals`, `python-pytest`, `web-e2e` | `qa-security-reg` skill and security regression baseline (BOLA/BFLA/Mass Assignment, CORS, JWT, SSRF, Rate Limiting, LLM guardrails, secret scan) with `QAKIT_SEC_ALLOWLIST` kill switch. |
| `site-crawl` | `web-e2e` | `qa-site-crawl` skill and bounded same-origin Playwright smoke-crawler (`tests/crawl.spec.ts`) checking `sitemap.xml` and internal links for 4xx/5xx, `console.error`/`pageerror`, broken images, and SEO meta tags (`test-results/crawl-report.json`). |
| `ci-pipeline` | All presets | Managed GitHub Actions workflow (`.github/workflows/qa-quality-gates.yml`) tailored to the active preset. |
| `mcp-config` | All presets | Starter `.mcp.json` configuration and `qa-mcp-server` skill wiring AI clients to `qakit mcp`. |
| `hooks` | All presets | Claude Code (`.claude/settings.json`), GitHub Copilot (`.github/hooks/qakit.json`), and Antigravity (`.agents/hooks.json`) hooks enforcing QA gates deterministically: PreToolUse/`preToolUse` guards blocking heavy k6 profiles (`block-heavy-k6.sh`) and edits to existing QA/linter/hook configs (`protect-qa-config.sh`), plus a Stop/`sessionEnd` hook running the preset's lint/test gates (or custom `verify.gates`, which blocks when `qakit` is not on PATH). Both PreToolUse guards are guardrails against accidental agent actions, not a security boundary against shell redirection or wrapper scripts; individual hooks can be opted out by humans via `QAKIT_DISABLED_HOOKS`. |
| `git-hooks` | All presets | Client-agnostic Git hooks (`.githooks/pre-commit` for secret scanning + `qakit status`, `.githooks/pre-push` for `qakit audit` + `qakit verify`) working across all AI clients (`agy`, `aider`, `claude`, `cline`, `codex`, `copilot`, `cursor`, `gemini`, `opencode`, `vibe`, `windsurf`, `zed`). Enable with `git config core.hooksPath .githooks` (review `verify.gates` in `.qakit.json` first: `pre-push` runs them); a missing `qakit` binary blocks the commit/push with install instructions instead of skipping the gates. |
| `test-data` | All presets | `qa-test-data` skill (stateless builders, deterministic uniqueness, clock control via `page.clock`/`vi.useFakeTimers`/`freezegun`, parallel worker isolation, container/DB cleanup) plus zero-shared-state factory starters for `go-api`, `python-pytest`, `vitest`, and `web-e2e`. |
| `contract-openapi` | All presets | `qa-contract-openapi` skill treating `openapi.yaml`/`openapi.json` as an authoritative test specification (Schemathesis or Dredd), plus starter templates for `python-pytest`, `vitest`, and `go-api`. |
| `mutation` | All presets | `qa-mutation` skill giving `qa-review`/`qa-writer` an objective measure of assertion strength ("tests pass, but do they kill mutants?"), plus starter configs for Stryker (`vitest`, `web-e2e`), mutmut (`python-pytest`), and gremlins (`go-api`). |
| `flaky-quarantine` | All presets | `qa-flaky-quarantine` skill and an unmanaged `.qakit.quarantine.json` starter honored by `qakit verify`: active entries keep running the flaky gate without blocking CI, and once `expires` passes the gate blocks again. Manage entries with `qakit quarantine list\|add\|remove\|prune` instead of hand-editing the file. |
| `visual-regression` | `ai-overlay`, `web-e2e` | `qa-visual-regression` skill enforcing deterministic Playwright `toHaveScreenshot` checks (pinned OS/fonts, `animations: "disabled"`, dynamic masking, zero blind `--update-snapshots`) plus an opt-in visual spec starter for `web-e2e`. |
| `network-mocking` | All presets | `qa-network-mocking` skill enforcing deterministic mocking of unstable external APIs (MSW `onUnhandledRequest: "error"`, Playwright `page.route`/HAR replay, Python `respx`/`httpx.MockTransport`) plus starter helpers for `web-e2e`, `vitest`, and `python-pytest`. |
| `ci-diagnostics` | All presets | `qa-ci-diagnostics` skill enforcing CI failure observability (Playwright `trace: "retain-on-failure"`, fail on `pageerror`/`console.error`, `X-Request-ID`/`traceparent` correlation, PII scrubbing) plus correlation/error-guard starters for `web-e2e`, `api-only`, and `python-pytest`. |

## 🔌 Supported AI Client Adapters
- `agy` — `AGENTS.md`, `.agents/skills/` (Google Antigravity)
- `aider` — `CONVENTIONS.md`, `.aider.conf.yml` (`read:` list) pointing at `AGENTS.md`, `.agents/skills/` (Aider; no native `AGENTS.md` support)
- `claude` — `CLAUDE.md` (`@AGENTS.md`), `.claude/skills/`, `.claude/agents/`
- `cline` — `AGENTS.md`, `.agents/skills/` (Cline; an existing `.clinerules/` is left untouched)
- `codex` — `AGENTS.md`, `.agents/skills/`
- `copilot` — `.github/copilot-instructions.md`, `.github/agents/*.agent.md`, `.agents/skills/` (GitHub Copilot)
- `cursor` — `AGENTS.md`, `.agents/skills/`, `.cursor/agents/*.md` (Cursor)
- `gemini` — `GEMINI.md` (`@./AGENTS.md`), `.agents/skills/`
- `opencode` — `AGENTS.md`, `.opencode/skills/`, `.opencode/agents/*.md` (OpenCode)
- `vibe` — `AGENTS.md`, `.agents/skills/`, `.vibe/agents/*.toml`, `.vibe/prompts/*.md`
- `windsurf` — `AGENTS.md`, `.agents/skills/` (Windsurf/Cascade; a root `AGENTS.md` is always-on)
- `zed` — `AGENTS.md`, `.agents/skills/` (Zed; `.rules` is deliberately not emitted, because Zed reads the first match of a fixed filename list and `.rules` would shadow `AGENTS.md`)

Clients that read `AGENTS.md` natively (`agy`, `cline`, `codex`, `windsurf`, `zed`) get no client-specific rule file on purpose — a second copy would split the single source of truth and eat the client's context budget. `aider` is the exception: it has no `AGENTS.md` support, so the adapter ships `CONVENTIONS.md` plus an unmanaged `.aider.conf.yml` whose `read:` list loads both files into every session. Cline is an extension with no reliable CLI binary, so `qakit doctor` does not probe it.

Shared files (`AGENTS.md` and `.agents/skills/`) are automatically deduplicated. Local overlays (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md`, and starter project files) are marked `managed: false` in `.qakit.json` and are never overwritten (even with `--force`) or recreated if intentionally deleted. SHA-256 digests normalize CRLF/LF line endings so Windows checkouts never cause false drift.

## 📦 Installation

Install a prebuilt binary without needing a Go toolchain (manifests are published on every GitHub Release):

```bash
# macOS / Linux (Homebrew)
brew install --formula https://github.com/marekbrtkwcz/qakit/releases/latest/download/qakit.rb

# Windows (Scoop)
scoop install https://github.com/marekbrtkwcz/qakit/releases/latest/download/qakit.json

# Windows (Winget — download & extract qakit-winget-manifests.zip from Releases)
winget install -m ./winget

# Go toolchain
go install github.com/marekbrtkwcz/qakit/cmd/qakit@latest
```

## 🚀 Quick Start

```bash

# Check local environment (runtimes + AI CLIs + MCP stdio check; a managed repo treats a missing `qakit` on PATH as an error)
qakit doctor
qakit doctor --dir ./path/to/repo
qakit doctor --check git,qakit,go,golangci-lint,node,bun,python,uv,poetry,k6,pact,stryker,mutmut,gremlins,maestro,appium,adb,allure,agy,claude,gemini,vibe,codex,copilot,cursor,opencode,zed,windsurf,aider,mcp
                                                         # pact preset requires the pact CLI; the mutation module requires the preset's runner (stryker/mutmut/gremlins)
qakit doctor --env                                     # verify every .env.example variable is set in env or local .env (values are never printed; placeholder values like changeme/xxx/TODO count as missing)

# Browse available presets, modules, and adapters
qakit list

# Interactive TUI wizard (in a TTY with no flags)
qakit init

# Preview or initialize a domain preset (flag-first; --go-module for go-api, --overlay for team skills)
qakit init --preset web-e2e --adapters all --dry-run
qakit init --preset web-e2e --adapters agy,claude,codex --dir ./path/to/repo
qakit init --preset web-e2e --adapters agy,claude --install --dir ./path/to/repo
qakit init --preset go-api --go-module github.com/acme/orders-api --dir ./path/to/repo
qakit init --preset ai-overlay --overlay https://github.com/acme/qa-overlay.git#main --dir ./path/to/repo

# Omit --preset and init proposes one from the repository stack (see below)
qakit init --dir ./path/to/repo
qakit init --dir ./path/to/repo --no-detect   # keep the ai-overlay default

# A fresh directory is put under Git too: init runs `git init -b main` and commits
# what it wrote (never a nested repository, never an ignored file; git-hooks also
# sets core.hooksPath=.githooks; --dry-run only plans it)
qakit init --preset web-e2e --adapters all --dir ./path/to/repo
qakit init --preset ai-overlay --no-git --dir ./path/to/repo   # keep it out of Git

# Generate a single file following the active preset's conventions
# (never overwrites an existing file without --force, never tracked in .qakit.json)
qakit gen test tests/api/login.spec.ts          # test file (correlation headers with ci-diagnostics)
qakit gen test tests/test_login.py --name "login rejects wrong password" --dry-run
qakit gen page LoginPage                          # web-e2e page object at src/pages/LoginPage.ts
qakit gen fixture tests/fixtures/api.ts           # web-e2e Playwright fixture (test.extend)
qakit gen data tests/data/users.json --seed 42 --count 5   # deterministic JSON test data

# Attach or detach optional modules (with or without leading '+')
qakit add ux-wcag security-reg ci-pipeline --dir ./path/to/repo --dry-run
qakit add ux-wcag security-reg ci-pipeline --dir ./path/to/repo
qakit add bug-triage --dir ./path/to/repo   # RCA loop: qa-triage -> red test -> fix -> verify 2x -> qa-review
qakit remove ux-wcag --dir ./path/to/repo

# Check drift, silent skips/expired waivers, and inspect unified diffs (read-only)
qakit status --dir ./path/to/repo
qakit diff --dir ./path/to/repo
qakit audit --dir ./path/to/repo                    # detect unwaived/expired skips, tautologies, empty catches/tests, runner weakening (exit 2)
qakit audit --dir ./path/to/repo --ratchet          # fail if coverage thresholds (fail_under/coverageThreshold), baseline, or waivers regressed vs HEAD
qakit audit --dir ./path/to/repo --write-baseline   # legacy repo: accept existing findings once, fail only on NEW ones
qakit audit --dir ./path/to/repo --prune-expired --dry-run   # remove expired qakit-waiver: comments (standalone lines only; --dry-run shows what would go)
qakit audit --dir ./path/to/repo --sarif audit.sarif  # SARIF 2.1.0 for code scanning (findings + waived/baselined as suppressed)
qakit check --dir ./path/to/repo --ratchet --sarif check.sarif --github-summary  # doctor + status + audit + verify in one pass
qakit explain skip-test                              # why a rule exists, before/after fix, and valid waiver/opt-in syntax
qakit explain web-e2e                                # what a preset installs and which tools it requires
qakit explain ci-diagnostics                         # what a module adds (skills, files) and which presets it supports
qakit explain workflow                               # built-in offline QA guides: workflow, proof-standards, flaky, mcp, ci, radar
qakit radar --dir ./path/to/repo --outdated-only --security  # upstream check (npm/PyPI/GitHub/OSV.dev CVEs, deprecated/archived, biome $schema drift)
qakit report --dir ./path/to/repo --last 20          # local trend report from opt-in .qakit/history.jsonl (enable via --record)
qakit report --html build/qakit-report.html          # self-contained single-file HTML report (zero external assets, light/dark mode)
qakit report --compare 20                            # latest 20 runs vs the 20 before: pass-rate delta, new flaky gates, new failures (release review)
qakit report --github-summary                        # append the flaky/quarantine trends to $GITHUB_STEP_SUMMARY (--summary writes a Markdown file)
qakit report --pyramid                               # add the static test-pyramid distribution (unit / api / e2e / perf) and inverted-pyramid warning
                                                         # thresholds are configurable in .qakit.json, e.g. "report": {"pyramid": {"minUnitPct": 50, "maxE2ePct": 10}}
qakit report --junit results/ --allure allure-results/  # export Allure 2 result files (one per unique test case) from JUnit XML;
                                                         # render HTML with the Allure CLI: allure serve allure-results/
qakit upgrade --check --dir ./path/to/repo           # offline binary vs .qakit.json version check (exit 2 if sync/upgrade needed)
qakit overlay status --dir ./path/to/repo --check   # read-only upstream pin check (exit 2 if outdated)
qakit quarantine list --dir ./path/to/repo          # bounded flaky-gate quarantine: entries, expiry, days left (max 30 days)
qakit quarantine add --dir ./path/to/repo --gate tests --owner @you --expires 2026-12-24 --reason "CI timeout" --yes

# Local dev loop: re-run the affected gates whenever files change (same --since selection as verify)
qakit watch --dir ./path/to/repo                    # Ctrl-C stops; --tags smoke narrows like verify --tags
qakit watch --max-runs 1                             # run once and exit (CI smoke)

# Mutation testing gate (needs the mutation module: qakit add mutation)
qakit mutation run --dir ./path/to/repo --threshold 80   # exit 5 when the score is below 80%
qakit quarantine remove --gate tests                # release a gate so its failures block again (prune drops expired entries)
# Exit codes: 0 = clean, 2 = drift/findings (status / audit / overlay status --check), 3 = sync conflicts, 4 = verify failed, 5 = mutation score below threshold, 1 = runtime error

# Run the preset's quality gates twice in a row ("green twice")
qakit verify --dir ./path/to/repo
qakit verify --dir ./path/to/repo --json
qakit verify --dir ./path/to/repo --gate tests --fail-fast
qakit verify --dir ./path/to/repo --last-failed      # re-run only gates that failed or flaked in the latest recorded run
qakit verify --dir ./path/to/repo --junit build/junit.xml --sarif build/verify.sarif

# Safely update managed files and prune unmodified orphans
qakit sync --dir ./path/to/repo --dry-run
qakit sync --dir ./path/to/repo

# Safely remove managed files and .qakit.json (never deletes AGENTS.md or local overlays)
qakit uninstall --dir ./path/to/repo --dry-run
qakit uninstall --dir ./path/to/repo

# CI / plain ASCII or machine-readable JSON output (or set NO_COLOR=1)
qakit status --plain
qakit status --json

# Run as an MCP server over stdio (Tools, Resources, Prompts)
qakit mcp
```

## 🧭 Stack Detection (`qakit init`)

Without `--preset`, `qakit init` reads the repository and only SUGGESTS a preset — the ai-overlay default is installed and the evidence is printed (`detected go-api from go.mod — suggested only, not installed; re-run with --preset go-api to install it`). The TUI preselects the same option for confirmation, and nothing is guessed silently:

| Repository evidence | Proposed preset |
| --- | --- |
| `playwright.config.{ts,mts,cts,js,mjs,cjs}` | `web-e2e` |
| `go.mod` | `go-api` |
| `pyproject.toml`, `uv.lock`, `poetry.lock`, `Pipfile`, `setup.py`, `setup.cfg`, `tox.ini`, or `pytest.ini` | `python-pytest` |
| `package.json`: `@pact-foundation/pact`, or `tests/consumer/*.pact.test.ts` | `pact` |
| `package.json`: k6 tooling / `k6 run` script, or TypeScript files under `k6/` | `perf-k6` |
| `datasets/*.jsonl`, or `tests/*.eval.test.ts` / `tests/evals/*.ts` | `llm-evals` |
| `package.json`: `@playwright/test` | `web-e2e` |
| TypeScript bin entry point (`src/bin.ts`, `bin` pointing at a `.ts` file) | `qa-tooling` |
| `package.json`: `vitest` (or `vitest.config.ts`) | `vitest` |
| `package.json`: `node --test` script or `zod` | `api-only` |
| `requirements.txt` / `requirements-dev.txt` (only when `package.json` proposes nothing) | `python-pytest` |
| nothing recognized | `ai-overlay` (default) |

Precedence: Playwright config → `go.mod` → Python project files → `package.json` tooling (pact > k6 > evals > Playwright dep > CLI bin > vitest > `node --test`) → `requirements*.txt`. Detection never installs anything by itself: an existing `.qakit.json` is kept on re-init, `--preset` installs explicitly, and `--no-detect` silences the suggestion (plain `ai-overlay` default). `--json` exposes the suggestion as `detected: true` plus a `detection` object with the signals and notes it used.

## 🤖 MCP Server (`qakit mcp`)

`qakit` includes a zero-dependency **Model Context Protocol (MCP)** server over `stdio` exposing:
- **Tools:** `qakit_doctor`, `qakit_doctor_fix`, `qakit_list`, `qakit_status`, `qakit_diff`, `qakit_audit`, `qakit_explain`, `qakit_radar`, `qakit_overlay_status`, `qakit_report`, `qakit_init`, `qakit_gen`, `qakit_verify`, `qakit_check`, `qakit_sync`, `qakit_add`, `qakit_remove`
- **Resources:** embedded skills (`qakit://skills/<name>`), agent roles (`qakit://agents/<name>`), preset overlays (`qakit://presets/<name>/AGENTS.md`), and module docs (`qakit://modules/<name>`)
- **Prompts:** QA roles (`qa-planner`, `qa-writer`, `qa-refactor`, `qa-review`, `qa-flaky-hunter`, `qa-test-gap`, `qa-triage`, `qa-ux-auditor`) with optional `task` and `dir` arguments that automatically attach the repository's local `AGENTS.md`

Attach the starter `.mcp.json` and `qa-mcp-server` skill to any initialized repo:

```bash
qakit add mcp-config --dir ./path/to/repo
qakit doctor --check mcp
```

Generated `.mcp.json` (project-level format used by **Claude Code** and compatible MCP clients):

```json
{
  "mcpServers": {
    "qakit": {
      "command": "qakit",
      "args": ["mcp"]
    }
  }
}
```

For clients that store MCP config outside the repository root, copy the same `"qakit"` server entry into your client's config file (e.g. `claude_desktop_config.json` for Claude Desktop, or `.vibe/config.toml` for Mistral Vibe).

### Protocol revisions, progress and cancellation

The server speaks both eras of the protocol:

| Revision | Handshake | Result envelope |
| --- | --- | --- |
| `2026-07-28` (newest) | stateless: every request carries `_meta["io.modelcontextprotocol/protocolVersion"]` + `clientCapabilities` | `resultType`, `ttlMs`/`cacheScope` on catalogs, `_meta.serverInfo`, `server/discover` instead of `ping` |
| `2025-11-25`, `2025-06-18`, `2025-03-26` | `initialize` → `notifications/initialized` | plain results, `ping` answered |

`server/discover` always answers with `supportedVersions` (newest first), so a client can pick a revision before its first call; an unknown revision is rejected with `-32022` and the supported list, and a stateless request without `clientCapabilities` with `-32602`.

Requests run **concurrently** with a serialized writer, so a long call never blocks the connection:

- `qakit_verify` emits `notifications/progress` for every gate run when the call carries a `progressToken` (`total` = gates × 2 rounds, strictly increasing, one message per start/finish), and stops when the call returns.
- `notifications/cancelled` with that request's `requestId` kills the running gate's process tree, skips the remaining gates and — as the spec requires — produces **no response** for the cancelled id. The engine reports such a run as `cancelled: true` with an explicit note, so a cancelled run can never be mistaken for a pass.
- Responses may arrive out of order: dependent calls must wait for the response of the call they depend on, as MCP clients already do.

## ⚙️ Custom Verification Gates (`.qakit.json`)

For `ai-overlay` repositories (or any custom tech stack), declare repository-level gates in `.qakit.json`. Both `qakit verify` and the `ai-overlay` Stop hook execute them twice in a row ("green twice"), and `qakit sync`/`add`/`remove` preserve the block:

```json
{
  "verify": {
    "gates": [
      { "name": "vet", "command": ["go", "vet", "./..."] },
      { "name": "tests", "command": ["go", "test", "-count=1", "./..."] }
    ]
  }
}
```

> **Security:** gates are arbitrary commands with your user's permissions — treat `verify.gates` like a `Makefile` or `npm test` script. Review them before running `qakit verify` or enabling `git-hooks`/`hooks` in a repository you did not write. Over MCP, `qakit_verify` runs custom gates only when they match the committed `HEAD` version of `.qakit.json`, so an agent cannot edit the manifest and execute new commands without a reviewed commit.

### `qakit verify` options

| Flag | Effect |
| --- | --- |
| *(default)* | Runs every gate twice; progress (gate start, live output, badge) streams to **stderr**, the result table to **stdout** |
| `--gate <name>` | Runs only the named gate, repeatable; an unknown name fails with the available gates listed |
| `--last-failed` | Re-runs only gates that failed or flaked in the latest recorded `verify`/`check` run from `.qakit/history.jsonl` (never appends partial runs to history) |
| `--tags <a,b>` | Runs only gates tagged with any of these labels (declared as `"tags"` on the gate in `.qakit.json`) **plus all untagged gates** (lint, typecheck — infrastructure, not a test suite); a tag matching no gate fails with the available tags listed. The result carries `tags` and `skippedGates` in JSON — a tagged run is not a full-suite run. Refuses to combine with `--gate` and `--record` |
| `--shard <i>/<n>` | Runs only the i-th of n shards of the gate list (positional split, so the union of shards 1..n is the full list); the result carries `shard` and `skippedGates` in JSON — a green shard is not a green suite |
| `--since <rev>` (alias `--changed`) | Runs only gates whose `paths` globs match files changed relative to the given git revision (`git diff` scope: committed + uncommitted, not untracked); gates without `paths` always run, and zero matches exits 0 with a note. With `--recursive`, each changed file belongs to its deepest workspace: a workspace runs only when it owns a change or when a manifest it `extends` does (root changes reach root-inheriting workspaces), and untouched workspaces are reported as `skipped` |
| `--fail-fast` | Stops at the first failing run — later gates and the second round never start (`aborted: true` in JSON) |
| `--junit <path>` | JUnit XML: one `<testsuite>` per round, one `<testcase>` per gate run, `<failure>` with the captured output |
| `--sarif <path>` | SARIF 2.1.0: one rule per gate, one `error` result per failing run (uploadable to code scanning) |
| `--json` | Machine-readable result on stdout, no live progress |

**Flaky gates:** because every gate runs twice, a gate that passes in one round and fails in the other is reported as flaky (`flakyGates` in JSON, a `Flaky:` line in the summary). That is a nondeterministic test to stabilize (timing, ordering, shared state), not product logic to change.

**Scoping gates with `paths`:** an optional `"paths"` array on a gate (slash-separated globs such as `src/` or `docs/*.md`) scopes it for `qakit verify --since <rev>` (alias `--changed`, the same base-revision concept `qakit audit`/`qakit check` express with `--since`) — the gate runs only when a changed file matches. A gate without `paths` always runs. `--shard` and `--since` refuse to combine with `--gate` (both already narrow the run) and with `--record` (a partial run must not enter the trend history). `qakit check --since <rev>` scopes both stages at once: the audit (and ratchet base) only looks at changes since the ref, and the verify stage applies the same selection; `check` also takes `--gate`, `--shard i/n`, and `--junit <path>` for the verify stage.

**Selecting suites with `tags`:** tag a test-runner gate per suite and pick the suite at run time — `qakit verify --tags smoke` before a commit, `--tags regression` in CI. Tags are single words (no commas/spaces), matched case-insensitively, and compose with `--shard`/`--since`:

```json
{
  "verify": {
    "gates": [
      { "name": "lint", "command": ["npm", "run", "lint"] },
      { "name": "tests-smoke", "command": ["npx", "playwright", "test", "--grep", "@smoke"], "tags": ["smoke"] },
      { "name": "tests", "command": ["npx", "playwright", "test"], "tags": ["regression"] }
    ]
  }
}
```

An untagged gate always runs; a tagged gate runs only when its tags intersect `--tags`. The same `tags` array is accepted by the MCP `qakit_verify` tool.

**Flaky-gate quarantine (`.qakit.quarantine.json`, `flaky-quarantine` module):** a known-flaky gate can be made non-blocking for a bounded time while it is stabilized. The gate still runs on every `qakit verify`; its failures are reported in `quarantinedGates` instead of failing the run, and once `expires` passes the entry itself fails the run (`expiredQuarantine`) until it is removed.

```json
{
  "schemaVersion": 1,
  "entries": [
    { "gate": "e2e", "owner": "@alice", "expires": "2027-01-10", "reason": "#123 intermittent timeout in checkout flow" }
  ]
}
```

Quarantine silences a gate, so it is guarded like the gates themselves: `expires` may be at most **30 days** ahead (a later date fails `qakit verify`), `qakit_verify`/`qakit_check` over MCP honor only entries committed at `HEAD`, `qakit audit --ratchet` fails when entries are added or an `expires` date is pushed later, and the `hooks` module blocks agent file-edit tools from creating or editing the file. Adding a quarantine entry is a human, reviewed decision. `qakit quarantine list|add|remove|prune` is the supported writer: it applies the same validation plus past-date and duplicate-gate checks, it refuses to mutate without a terminal unless `--yes` is passed, and it is deliberately absent from MCP.

Reports are written before the exit code is decided, so a failing run still leaves artifacts for CI. A repository without gates writes no report — an empty suite must never read as green.

## 🔎 Silent-Skip Audit (`qakit audit`)

| Flag | Effect |
| --- | --- |
| *(default)* | Fails (exit 2) on any unwaived skip/suppression, invalid waiver, or expired waiver |
| `--write-baseline` | Accepts every current finding as existing debt in `.qakit.audit-baseline.json` and exits 0; commit the file |
| `--baseline <path>` / `--no-baseline` | Use another baseline file / ignore the baseline and report everything |
| `--sarif <path>` | SARIF 2.1.0 report: findings as errors at file:line, active waivers, opt-ins, and baselined findings as suppressed notes |
| `--since <ref>` | Report only findings on lines changed since the merge base of `<ref>` and `HEAD` (incl. staged, unstaged, untracked) |
| `--exclude <path\|glob>` | Skip paths (repeatable) |

Two kinds of adjacent comment (same line, or up to two comment lines above) accept a finding:

- **`qakit-waiver: owner=@name expires=YYYY-MM-DD reason="..."`** — temporary debt on any rule; it fails again once it expires.
- **`qakit-optin: env=VAR_A,VAR_B reason="..."`** — a *skipped test* that runs once configured (live probes, provider verification, paid API calls). It never expires, applies to `skip-test` findings only, and is valid only when the file actually reads every named variable; anything else is an invalid waiver. Opt-ins are listed separately (`optIns` in JSON, `opt-in(s)` in the summary) so reviewers still see what does not run by default.

The baseline is applied automatically when `.qakit.audit-baseline.json` exists (CLI, `qakit_audit` over MCP, git hooks, and CI alike). Entries match by file, rule, and normalized source line — not line numbers — so edits elsewhere in a file keep them matched; a second copy of a baselined line is a new finding. Fixed entries are reported so the baseline only shrinks: review changes to it like code.

Every scaffold passes its own audit: the configuration-gated probes in `security-reg`, the `llm-evals` live run, and the `pact` provider verification carry `qakit-optin` comments, and a test initializes every preset with every compatible module and audits the result.

Beyond per-line rules, the audit also checks block-level "lying test" patterns that survive line-based scanning: **`assertion-free-test`** flags a test whose whole body has no assertion (`test`/`it`/`def test_*`/`func Test*`), **`weak-only-assert`** flags a test whose only assertions are `toBeDefined()`/`toBeTruthy()`/`assert x is not None`/`t.Fail()`, and **`swallowed-error`** flags a multi-line `catch { return }` / `except ...: return`. The same applies to cross-file invariants: **`duplicate-test`** flags a test name that appears in more than one file (runner name-based selection makes duplicates shadow each other), and **`missing-timeout`** flags a Playwright spec with no explicit timeout when no `playwright.config.*` sets one either. All honor the same adjacent `qakit-waiver` comments and `audit.disable` as every other rule (`qakit explain <rule>` for details).

The `ci-pipeline` module runs `qakit status` and `qakit audit` in a dedicated `qakit` job for every preset. Set the repository variable `QAKIT_CODE_SCANNING=true` to also upload the audit SARIF to GitHub code scanning (public repositories or GitHub Advanced Security), so findings appear as PR annotations on the offending line; the job holds `security-events: write` only for that upload, and fork PRs skip it.

Human output switches to plain ASCII automatically when stdout is not a terminal (redirects, pipes, CI logs).

## 🏗️ Monorepos (`workspaces` + `--recursive`)

Each service or package keeps its own `.qakit.json` (its own preset, modules, and adapters). The root manifest lists them with globs relative to the root:

```json
{ "workspaces": ["services/*", "packages/*"] }
```

```bash
qakit status --recursive      # root + every workspace; also diff (exits clean), report, audit, verify, check
qakit sync --recursive        # each workspace syncs with its OWN preset/modules/adapters
qakit init --recursive --preset vitest --adapters claude   # initializes only matching dirs without .qakit.json
```

- **Discovery:** without `workspaces`, `status`/`diff`/`report`/`audit`/`verify`/`check`/`sync --recursive` auto-discover directories with a `.qakit.json` up to 3 levels deep, skipping hidden directories, `node_modules`, `vendor`, `dist`, `build`, `target`, `.venv`, and `__pycache__`. `init --recursive` requires explicit globs and never initializes directories by auto-discovery.
- **Safety:** globs must be relative (no `..`, no absolute paths), and a workspace is never reached through a symbolic link at any path component, so recursive commands cannot read or write outside the repository.
- **Output and exit codes:** `--json` returns `{"root": ..., "workspaces": [{"dir": ..., "<result>": ..., "error": ...}]}`. The exit code is the worst result across workspaces (drift/findings `2`, conflicts `3`, verify failed `4`); a workspace that fails with an error makes the run exit `1`, also with `--json`. `diff --recursive` is the exception: it exits `0` even with drift, like the single-repo preview, and `report --recursive` treats a workspace without history as empty (`exists=false`). `check --recursive` runs the full pipeline per workspace; `--sarif`, `--summary`, and `--record` are not available in recursive mode.
- **Config inheritance (`"extends"`, schemaVersion 2):** a workspace manifest can point at a strict ancestor holding a `.qakit.json` (`"extends": ".."` for the root) instead of duplicating `verify.gates` and `audit.exclude`. The workspace's own gates win; with none of its own it runs the nearest ancestor's verify block (green-twice contract unchanged), and `audit.exclude` is the union of the whole chain (an ancestor's path entries stay anchored at the ancestor: root `api/gen` excludes `gen` inside the `api` workspace, root `docs/legacy` does not touch `api/docs/legacy`). Provenance is explicit: `status --json` carries an `inheritance` block (`chain`, `verifyFrom`, `auditFrom`) and `verify --json` carries `gatesFrom`. Modules and adapters stay per-workspace on purpose (`qakit add`/`remove` write the workspace manifest). Both `extends` and `workspaces` survive `qakit sync`.
- **`verify --recursive --since <rev>`:** each changed file belongs to its deepest workspace (the root owns files no workspace covers). A workspace runs its gates only when it owns a change or a manifest on its `extends` chain does — so a CI job for the root change runs the root plus every workspace inheriting from it, a change inside one workspace never wakes another, and untouched workspaces appear in `--json` as `skipped: true` with a note (never silently dropped; the run exits 0).
- **MCP:** recursive mode is CLI-only; MCP tools operate on one directory per call (pass each workspace's `dir`).

## 🏢 Team Overlays (`--overlay`)

Layer private company or team standards on top of built-in `core/` from a local directory or Git repository (supports `#branch-or-tag`, cleared with `--overlay none`):

```text
my-team-overlay/
  skills/<name>/SKILL.md     # adds or overrides skills across all adapters
  agents/<name>.md           # adds or overrides pipeline agent roles
  files/...                  # repository-owned starter files (managed: false)
  managed/...                # managed files kept in sync via SHA-256
```

Overlays may only contain regular files and directories: symlinks and other special files are rejected with an error, so an overlay can never read content from outside its own directory (for example `files/leak.txt -> ~/.ssh/id_rsa`).

```bash
qakit init --preset ai-overlay --overlay https://github.com/acme/qa-overlay.git#main
qakit sync                  # re-applies the locked overlay commit safely via SHA-256 digests
qakit overlay update        # explicitly fetch the latest upstream commit and move the pin
qakit overlay update --yes  # approve network fetch non-interactively (CI / scripts)
qakit overlay init ./my-team-overlay   # scaffold a new overlay repository (skills/, agents/, files/, managed/, README, validation workflow)
```

A remote overlay is pinned by commit SHA in `.qakit.overlay.lock` (commit it next to `.qakit.json`):

```json
{
  "schemaVersion": 1,
  "overlay": {
    "source": "https://github.com/acme/qa-overlay.git#main",
    "commit": "6bfa7f00fb9e7d87854053f25a93a6479ad6635e",
    "resolvedAt": "2026-01-02T03:04:05Z"
  }
}
```

`qakit status`, `qakit diff`, `qakit sync`, and the git hooks stay on the locked commit and reuse the cached clone offline — no network on every run, no silent upstream drift. Only `qakit overlay update` (or `qakit init --overlay ...`) moves the pin; stale cached clones for the same source are pruned on update, and `--overlay none` removes the lockfile.

## 🛡️ Quality Gates

```bash
go vet ./...
golangci-lint run ./...
go test -race -count=2 ./...
```

## 🗺️ Roadmap, Architecture & License

See [docs/ROADMAP.md](docs/ROADMAP.md) for the full architecture and phased plan (`v0.1.0` → `v1.0.0+`), [docs/CONTRACTS.md](docs/CONTRACTS.md) for CLI/manifest/MCP stability contracts, and [docs/OVERLAYS.md](docs/OVERLAYS.md) for authoring and pinning team overlays. Licensed under the [MIT License](LICENSE).
