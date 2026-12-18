# Changelog

All notable changes to `qakit` are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project adheres
to semantic versioning.

## [Unreleased]

## [1.14.3] — 2026-12-18

### Changed
- **GitHub Actions pins:** `setup-java` v6.3.0, `setup-dotnet` v6.1.0, and `setup-python` v7.1.0 in CI and `ci-pipeline` templates; `attest-build-provenance` v4.2.2 and a newer `action-gh-release` v3 in `release.yml`.

### Fixed
- **`ci-pipeline` Java workflows:** `java-junit` and `java-playwright` templates pinned `actions/setup-java` to a nonexistent commit, so generated workflows failed at setup. An offline test now requires each pinned action to use one SHA across CI and templates.
- **Release helper (`cmd/bump-version/`):** accept flags after the version (`v1.14.0 --dry-run`), compute all 7 files before writing any, fail when a file lacks the current version or `[Unreleased]` heading, replace whole version tokens only, preserve CRLF, and state that the `.syso` resources need manual regeneration. Added tests and an 85% CI coverage floor.

## [1.14.2] — 2026-12-18

### Fixed
- **CLI test isolation (`internal/cli/radar_test.go`):** clear `NO_COLOR` via `t.Setenv("NO_COLOR", "")` in `TestRadarCLIProjectMode` so default emoji-mode assertions pass deterministically in environments where `NO_COLOR` is set.

## [1.14.1] — 2026-12-18

### Added
- **Maven Central & NuGet support in `qakit radar` (`internal/toolradar/`):** added `SourceMaven` and `SourceNuGet` registry fetchers (Maven Central `maven-metadata.xml` and NuGet v3 flat container `index.json`, skipping prerelease versions), XML discovery for `pom.xml(.tmpl)` (resolving `<properties>` and build plugins) and `*.csproj(.tmpl)`, multi-preset `pyproject.toml.tmpl` discovery (including `python-playwright`), and OSV.dev batch vulnerability queries for `"Maven"` and `"NuGet"`.

### Changed
- **CI hardening (`.github/workflows/ci.yml`):** pinned Maestro CLI installation in `mobile-e2e` to release `cli-2.14.0` (`maestro.zip`) with SHA-256 verification instead of piping `get.maestro.mobile.dev` to `bash`; added per-package coverage floors for `internal/engine/audit` (85%), `internal/doctor` (83%), `internal/mcp` (78%), and `internal/toolradar` (78%).
- **Faster CLI test suite (`internal/cli/`):** added `t.Parallel()` across 53 isolated CLI tests in 18 test files.

### Fixed
- **`qakit watch` baseline snapshot race (`internal/engine/watch.go`, `internal/engine/watch_test.go`):** capture the initial directory snapshot before run 1 so edits saved during the initial run are never silently dropped, and make `TestWatchRerunsOnChange` deterministic with a bounded context timeout.
- **Windows test portability (`assets/hook_scripts_test.go`, `assets/protect_config_test.go`, `internal/engine/workspaces_test.go`):** skip WSL `System32`/`WindowsApps` `bash.exe` stubs in favor of Git Bash on Windows (leaving Linux/macOS behavior unchanged), and use `cmd /c exit 0` instead of Unix `true` in Windows workspace tests.

## [1.14.0] — 2026-12-16

### Added
- **New `java-playwright` preset (`assets/presets/java-playwright/`, 16 presets total):** Java 17+ JUnit 5 + Playwright Java E2E scaffold with Page Objects (`HomePage.java`), `BrowserContext` isolation per test, deterministic in-process `HttpServer` stub (`HomePageTest.java`), `qa-java-playwright` skill, Maven `exec-maven-plugin` Chromium install, stack detection from `pom.xml`/`build.gradle*` containing `playwright`, `doctor` (`java`/`mvn`), `verify` (`mvn -q -B verify`), and CI matrix integration.
- **Java (`.java`) & C# (`.cs`) support in `qakit audit` (`internal/engine/audit/`):** added `langJava` and `langCSharp` lexing, line rules (`@Disabled`/`@Ignore`/`Assumptions.assume*`, `[Fact(Skip=...)]`/`[Ignore]`, `Thread.sleep`/`Task.Delay`/`WaitForTimeoutAsync`, `page.pause`/`PauseAsync`, empty `catch`, XPath selectors, insecure HTTP client flags, secrets, prod URLs), block-level `assertion-free-test`, `weak-only-assert`, and multi-line `swallowed-error` scanning, plus Java/C# test-count ratchet support.
- **Multi-CI & preset workflows in `ci-pipeline` (`assets/modules/ci-pipeline/`):** added dedicated GitHub Actions workflows for `web-scraping`, `java-junit`, `java-playwright`, `dotnet-playwright`, and `python-playwright`, plus unmanaged starter templates for GitLab CI (`ci-variants/.gitlab-ci.yml`) and Azure Pipelines (`ci-variants/azure-pipelines.yml`).
- **Expanded `qakit gen test` (`internal/engine/gen.go`, MCP `qakit_gen`):** added test templates for `java-junit`, `java-playwright`, `dotnet-playwright`, and `python-playwright` (all 13 code presets covered).
- **Supply-chain security in `release.yml`:** added SPDX JSON SBOM generation (`anchore/sbom-action`) and keyless GitHub Artifact Attestations (`actions/attest-build-provenance`) for all release archives, checksums, SBOM, and package-manager manifests.
- **Release helper CLI (`cmd/bump-version/`):** single-command semver bumper (`go run ./cmd/bump-version [--dry-run] <version>`) updating all 7 versioned text files without rewriting changelog or roadmap history.

## [1.13.0] — 2026-12-16

### Added
- **3 new domain presets (15 presets total):**
  - **`java-junit`** (`assets/presets/java-junit/`): Java 17+ JUnit 5 + REST Assured contract testing scaffold (`pom.xml`, deterministic in-process stub server, `qa-java-junit` skill, `mvn -q -B verify` gate, `java`/`mvn` probes in `qakit doctor`).
  - **`dotnet-playwright`** (`assets/presets/dotnet-playwright/`): .NET 8 xUnit + Playwright .NET E2E scaffold (deterministic in-process `HttpListener` stub page, `qa-dotnet-playwright` skill, `dotnet build` + `dotnet test --no-build` gates, `dotnet` probe in `qakit doctor`).
  - **`python-playwright`** (`assets/presets/python-playwright/`): Python 3.11+ `pytest` + `pytest-playwright` E2E scaffold (`ruff` + `mypy --strict` + `pytest` gates via `pyenv.Detect`, deterministic stub server fixture, `qa-python-playwright` skill, stack auto-detection from `playwright` dependency).
- **Block-level anti-slop rules in `qakit audit` (`internal/engine/audit/blocks.go`):** added `assertion-free-test`, `weak-only-assert`, and multi-line `swallowed-error` across JS/TS, Go, and Python (with `TestMain`/subprocess-helper/helper-delegation guards, typed Python `-> None` & `expect(...)` support, `qakit explain`, and SARIF 2.1.0 output).
- **Grouped `qakit --help` (`internal/cli/root.go`):** commands are organized into `Setup & Sync`, `Quality Gates`, `Reporting & Diagnostics`, and `AI & MCP` Cobra groups.
- **Advisory module suggestions in `qakit init` (`internal/engine/detect_modules.go`):** proposes compatible modules (`contract-openapi`, `ci-pipeline`, `ux-wcag`, `site-crawl`, `mutation`) from repository markers without installing them implicitly.
- **`qakit trace --since <ref>` & always-fail orphaned IDs (`internal/engine/trace.go`, MCP `qakit_trace`):** scopes uncovered-scenario reporting to plan files changed since `<ref>` (PR view), while orphaned scenario IDs referenced in tests always fail.
- **`qakit check --pr-comment <path>` (`internal/engine/check.go`):** writes one compact PR-ready Markdown block combining stage verdicts, traceability/orphaned IDs, and the flaky/failure delta vs the previous recorded run (`report --compare 1`).
- **Expanded `qakit gen` (`internal/engine/gen.go`, MCP `qakit_gen`):** added `gen test` support for `web-scraping`, `mobile-e2e`, `llm-evals`, and `pact` (9 presets total), plus `gen screen <Name>` for `mobile-e2e` Screen Objects.

### Changed
- **Node presets npm 12+ compatibility:** added `"allowScripts": { "esbuild": true }` to all Node/TS preset `package.json` templates so `npm install` runs cleanly without lifecycle-script warnings on npm 12+.

## [1.12.1] — 2026-12-16

### Fixed
- **Git init guards (`internal/engine/gitinit.go`, `internal/engine/engine.go`):** `qakit init` now skips creating a Git repository when conflicts are reported (exit code 3) or when no files were written on a re-init (preventing a partial or `.qakit.json`-only initial commit).
- **`web-scraping` preset (`scripts/scrape.ts`, `qakit init --install`):** `scripts/scrape.ts` now loads validated settings from `config/env.ts` (`getConfig()`) and enforces `RATE_LIMIT_MS` before fetching; `qakit init --install` and the interactive TUI wizard now also run `npx playwright install chromium` for `web-scraping`.
- **`qa-pipeline` skill & docs/MCP contracts (`assets/core/skills/qa-pipeline/SKILL.md`, `docs/CONTRACTS.md`, `internal/mcp/tool_schemas.go`, `README.md`, `AGENTS.md`, `docs/ROADMAP.md`):** clarified optional `bug-triage` fallback and read-only `qa-planner` plan persistence; documented offline guides in `qakit explain` / `qakit_explain`, `qakit_radar` / `qakit_gen` in MCP contracts, all 6 core roles, and updated `qakit doctor --check` examples.

## [1.12.0] — 2026-12-15

### Added
- **New `qa-pipeline` core orchestrator skill (`assets/core/skills/qa-pipeline/SKILL.md`):** single-prompt entry point for running the full 4-stage QA workflow (`qa-planner` -> `qa-writer` -> `qa-refactor` -> `qa-review`) across all presets and test types (API, Web E2E, Mobile, Performance, Security, WCAG, unit/contract, LLM evals), with automatic routing to `qa-bug-triage` / `qa-flaky-hunter` / Fast-Track, active preset/module skill handoff, `qakit audit` + `qakit verify` (2x green) stage gates, and fresh-context `qa-review` + Approval Gate.

## [1.11.0] — 2026-12-15

### Added
- **`qakit init` creates the Git repository (`internal/engine/gitinit.go`, MCP `qakit_init`):** a target outside any work tree now gets `git init -b main` plus one initial commit holding exactly the files init wrote and `.qakit.json` (ignored paths are never force-added, and with no `user.name`/`user.email` configured the commit uses the reported fallback identity `qakit <qakit@localhost>`), so `verify --changed`/`--since`, `audit --since`, and `watch` no longer start from "unknown revision". A directory already inside a work tree is left untouched (no nested repository, which would make `git rev-parse --show-prefix` report `""` in a monorepo), `git-hooks` also sets `core.hooksPath=.githooks`, `--dry-run` only plans the step, a missing git binary skips it instead of failing, `--no-git` opts out, `--json` reports a `git` object (`initialized`, `branch`, `commit`, `files`, `skipped`), and an explicit `Git:` line appears in plain output. Over MCP the new `git` argument defaults to `false`.

### Fixed
- **`web-e2e` preset is now ESM (`assets/presets/web-e2e/files/package.json`):** `package.json` sets `"type": "module"` like every other JS/TS preset, so the ESM-syntax `playwright.config.ts`, `scripts/`, `src/`, and `tests/` files are unambiguously ES modules under `module: NodeNext` (previously the package defaulted to CommonJS even though all generated code used `import`).

## [1.10.0] — 2026-12-15

### Added
- **New `site-crawl` attachable module (`assets/modules/site-crawl/`):** `qa-site-crawl` skill and bounded same-origin Playwright smoke-crawler (`tests/crawl.spec.ts`) for `web-e2e` checking `sitemap.xml` and internal links for 4xx/5xx, `console.error`/`pageerror`, broken images, and basic SEO/meta tags (`test-results/crawl-report.json`).
- **New `web-scraping` domain preset (`assets/presets/web-scraping/`):** ethical, deterministic data extraction scaffold (`cheerio` + Playwright + Zod + Biome, `src/robots.ts` `robots.txt` compliance parser, `src/extractor.ts` pure parser, `scripts/scrape.ts`, `scripts/clean.ts`, `scripts/menu.ts`, and 100% offline HTML fixture tests under `tests/`, plus `detect`/`doctor`/`verify` integration — 12 presets and 16 modules total).
- **Mobile E2E hardening (`mobile-e2e`, `audit`, `doctor`):** added `driver.pause`/`browser.pause` (`hard-sleep`), `$("//...")`/`$$("//...")` (`fragile-selector`), and `wdio.conf.*` `retries > 0` (including ternary conditionals) detections in `qakit audit`; added optional `adb` probe in `qakit doctor`; set `retries: 0` + `@wdio/junit-reporter` (`wdio-report/junit/`) in `wdio.conf.ts`; removed stale `maestro --dry-run` references; added `assets/presets/mobile-e2e/skills/qa-mobile-e2e/references/hybrid-and-cross-platform.md`.

## [1.9.0] — 2026-12-15

### Added
- **`qakit radar` (`internal/toolradar/`, `internal/cli/radar.go`, `cmd/toolradar/`, MCP `qakit_radar`):** on-demand upstream version, security & health radar querying npm (including `deprecated` warnings), PyPI, GitHub Releases (including `archived` status), and keyless OSV.dev CVE batch API (`--security`), plus `biome.json` `$schema` vs `package.json` drift and `engines.node`/`requires-python` vs `doctor.MinVersion` drift detection (`--dir`, `--presets`, `--only`, `--outdated-only`, `--notes`, `--security`, `--markdown`, `--json`, `--plain`, `--timeout`).
- **Skill `references/*.md` support (`assets/embed.go`, `assets/overlay.go`, `internal/adapter/`):** optional supplementary Markdown files under `skills/<name>/references/` are loaded (both embedded and from team overlays) and emitted alongside `SKILL.md` across all adapters (`.agents/skills/`, `.claude/skills/`, `.opencode/skills/`), starting with `assets/presets/web-e2e/skills/qa-web-e2e/references/mixed-legacy-ui.md`.
- **Native plugin manifests:** added `.claude-plugin/plugin.json` and `.cursor-plugin/plugin.json` (version-pinned in `docs_consistency_test.go`).
- **`qakit verify --since` gate prioritization (`internal/engine/verify/selection.go`):** gates whose `paths` directly match changed files now execute ahead of unscoped catch-all gates so `--fail-fast` surfaces regressions in changed code immediately.
- **Preset dependency upgrades (`qakit radar`):** updated `python-pytest` (`pytest>=9.2.0`, `pytest-cov>=7.1.0`, `mypy>=2.4.1`, `ruff>=0.17.7`, `httpx>=0.29.0`), `mobile-e2e` (`webdriverio` & `@wdio/* ^10.0.0`, `appium ^4.0.0`), and `@biomejs/biome` + `biome.json` `$schema` (`2.6.11`) across all JS/TS presets.
- **CLI command icons & Windows 11 app icon:** emoji icons on all `qakit --help` commands and embedded Fluent Design multi-resolution Windows `.ico` + PE version metadata (`cmd/qakit/winres/`, `rsrc_windows_{amd64,arm64}.syso`).
- **`qakit report --html <path>` (`internal/engine/report_html.go`):** self-contained single-file HTML report (zero external CDN/assets, automatic dark/light mode).
- **Built-in offline QA topic guides in `qakit explain <topic>`:** `workflow`, `proof-standards`, `flaky`, `mcp`, `ci`, and `radar`.
- **`qakit verify --last-failed` (`internal/engine/history.go`, `internal/cli/verify.go`):** re-runs only gates that failed or flaked in the latest recorded run from `.qakit/history.jsonl`.
- **New `bug-bash` attachable module (`assets/modules/bug-bash/`):** exploratory QA & Feature Map workflow (`qa-bug-bash` skill + unmanaged `docs/features/TEMPLATE.md`, 15 modules total).
- **Audit hardening (`internal/engine/audit/`):** redacts matched secret values to `<redacted:secret>` in `Finding.Snippet` (including full 3-part JWTs), flags env-secret logging (`console.log(process.env.*SECRET*)`, `print(os.environ...)`, `fmt.Println(os.Getenv(...))`) under `hardcoded-secret`, and flags auto-generated framework IDs (`#ext-gen\d+`, `#textfield-\d+`, etc.) under `fragile-selector`.
- **Mixed / legacy UI & controlled browser-side JS guidance:** updated `qa-web-e2e` and `web-e2e` `AGENTS.md` with encapsulation patterns (`page.evaluate`/`waitForFunction` in `src/components/`), added Proof Standards to `qa-writer`/`qa-review`, Playwright MCP pairing to `mcp-config`, and in-memory `webhookSink.ts` (`127.0.0.1:0`) to `network-mocking`.

### Fixed
- **`qakit verify --last-failed` / `--gate`:** partial gate runs no longer auto-append to an existing `.qakit/history.jsonl`.
- **`qakit report --json`:** now writes `--html`, `--summary`, and `--github-summary` artifacts before emitting JSON output.
- **`qakit audit` (`hardcoded-secret`):** full 3-part JWTs (`header.payload.signature`) are now completely redacted in finding snippets.
- **`qakit radar`:** validates `--timeout > 0` and rejects combining `--json` with `--markdown`.

## [1.8.1] — 2026-12-15

### Added
- **Playwright `1.61–1.66` practices across skills & starters:**
  - Aria Snapshots (`toMatchAriaSnapshot`) and WebP screenshots (`v1.62+`) in `qa-web-e2e`, `qa-visual-regression` (+ `tests/visual.spec.ts`), `qa-ux-wcag`, and `qa-ci-diagnostics`.
  - Passkeys / WebAuthn virtual authenticators (`v1.61`), `AbortSignal` (`v1.62`), `failures-only` reporter & exclusive test locks (`v1.65`), and explicit retry policy (`v1.66`) in `qa-web-e2e`.
  - Optional `bun` runtime probe in `qakit doctor` (`v1.65` Bun runner support).
- **Silent retries detection in `qakit audit` (`runner-weakening`):** flags `retries > 0` and error-condition retry arrays (`retries: [...]`) in runner configs (`playwright.config.*`, `vitest.config.*`, `jest.config.*`) and `test.describe.configure({ retries: ... })` in JS/TS tests while permitting `retries: 0`.

### Fixed
- **`mobile-e2e` smoke gate in CI (`assets/presets/mobile-e2e/files/scripts/smoke.ts`):** replaced the non-existent `maestro test --dry-run` flag with deterministic structural validation of `flows/*.yaml` (`appId`, `---` separator, and steps) so the preset passes device-free CI verification.

## [1.8.0] — 2026-12-15

### Added
- **New `mobile-e2e` preset (`assets/presets/mobile-e2e/`):** Appium/WebdriverIO + Maestro scaffold with device-free CI smoke gates (`lint`, `typecheck`, `tests`, `smoke` via `maestro test --dry-run`), `qa-mobile-e2e` skill, and `qakit doctor` Maestro/Appium checks (11 presets total).
- **`qakit gen` & MCP `qakit_gen` (`internal/cli/gen.go`, `internal/engine/gen.go`):** generates preset-aware `test`, `page`, `fixture`, and `data` scaffolds from the command line or MCP.
- **`qakit watch` (`internal/cli/watch.go`, `internal/engine/watch.go`):** local dev loop that polls for file changes (with debounce) and re-runs targeted verification gates automatically.
- **`qakit mutation run --threshold` & MCP (`internal/cli/mutation.go`, `internal/engine/mutation.go`):** runs configured mutation testing tools (`stryker`, `mutmut`, `gremlins`) and fails with exit code `5` when the mutation score drops below the threshold.
- **Tag-based gate selection (`--tags` on `verify` and `check`, plus MCP):** filters verification gates by `tags` defined in `.qakit.json` (applied before `--shard`, guarded against `--record`).
- **New cross-file `qakit audit` rules & `--prune-expired` (`internal/engine/audit/`):**
  - `duplicate-test`: detects duplicate test names across files.
  - `missing-timeout`: detects network/HTTP test calls missing an explicit timeout.
  - `qakit audit --prune-expired`: automatically removes expired `qakit-waiver:` comment lines from source files.
- **Expanded `qakit report` & MCP `qakit_report`:**
  - `report --junit ... --allure <dir>`: exports Allure 2 result files with timestamps.
  - `report --compare <N>`: compares pass rate, gate failures, and durations between two consecutive history windows.
  - Configurable `report.pyramid` thresholds in `.qakit.json`.
- **`qakit explain <preset|module>` & MCP `qakit_explain`:** explains presets and modules alongside audit rules.
- **Expanded `qakit doctor` probes & `--env` placeholder detection:** adds probes for `pact`, `stryker`, `mutmut`, `gremlins`, and `allure` CLI, and treats placeholder values in `.env` as unset under `doctor --env`.

### Fixed
- **CI hygiene & `mobile-e2e` TypeScript imports:** resolved `gofmt` and `staticcheck QF1001` issues, added explicit `qakit-waiver` for `watch_test.go` polling sleep, configured `audit.disable: ["duplicate-test"]` for the template repository itself, and enabled `allowImportingTsExtensions` with `.ts` import in `mobile-e2e`'s `tests/unit/env.test.ts` for Node `--experimental-strip-types`.

## [1.7.0] — 2026-12-14

### Added
- **7 new `qakit audit` rules for flaky-by-design & test-hygiene antipatterns (`internal/engine/audit/`):**
  - `hard-sleep`: flags `.waitForTimeout(...)`, `new Promise((r) => setTimeout(...))`, `cy.wait(<ms>)`, `time.sleep(...)`, `asyncio.sleep(...)`, and `time.Sleep(...)` in test files (while ignoring `cy.wait("@alias")`, mock server timers, and production code).
  - `forced-action`: flags `force: true` / `force=True` on Playwright UI interaction methods (ignoring `fs.rmSync(..., { force: true })`).
  - `fragile-selector`: flags positional `.nth(<N>)` and raw XPath `locator("xpath=...")` / `locator("//...")` in JS/TS and Python tests.
  - `debug-leftover`: flags `page.pause()`, `frame.pause()`, `debugger;`, `breakpoint()`, and `pdb.set_trace()`.
  - `insecure-client`: flags `ignoreHTTPSErrors: true`, `rejectUnauthorized: false`, `verify=False`, `ignore_https_errors=True`, and `InsecureSkipVerify: true`.
  - `hardcoded-secret` & `prod-url-in-test`: flag hardcoded JWT bearer tokens, provider API keys (`AKIA...`, `ghp_...`, `sk-proj-...`, `glpat-...`, `xox...`), private key blocks, and production hostnames (`https://prod.*`, `https://*.production.*`, excluding RFC 2606 `*.example.*` and `localhost`) in test files.
  - Every new rule ships with full SARIF 2.1.0 metadata and `qakit explain <rule>` guidance.
- **`qakit audit --explain`:** prints a one-line fix instruction from `qakit explain` inline beneath each finding in standard, `--prune-baseline`, and `--recursive` output.
- **Test-count ratchet & `audit.disable` toggle (`internal/engine/audit/ratchet.go`, `internal/manifest/`):**
  - `qakit audit --ratchet` now compares test-definition counts (`test(`, `it(`, `def test_`, `func Test`) in modified or deleted test files against `HEAD`/`--since`, failing with `ratchet-regression` if tests were silently deleted.
  - `.qakit.json` supports `audit.disable` (inherited and deduplicated through `extends`, preserved by `sync`) to selectively disable individual rules on legacy repositories. `ratchet-regression` can never be disabled, unknown rule names fail loudly, and `--ratchet` blocks adding new rules to `audit.disable` (only removing entries is permitted).
- **`qakit trace` & MCP `qakit_trace` + `qakit check --trace`:** verifies traceability between markdown test plans (`docs/test-plans/**/*.md`, excluding `TEMPLATE.md`) carrying `CP-*`, `NB-*`, and `SD-*` scenario IDs and test files across JS/TS, Go, Python, Java, C#, and `.feature`. Uncovered `CP-*` scenarios exit `2`; `--strict` / `--trace-strict` also fails on uncovered `NB-*`/`SD-*` and orphaned test IDs.
- **SDET diagnostics in `qakit report` & MCP `qakit_report`:**
  - **Gate duration drift:** `.qakit/history.jsonl` records per-gate `gateDurationsMs`; `qakit report` computes `p50Ms`, `p95Ms`, `latestMs`, `driftPct`, and flags `regression: true` when a gate slows by `> +30%` over `p50` (with `>= 3` samples).
  - **Per-test-case JUnit XML parser (`--junit` / MCP `junitPaths`):** parses standard JUnit XML files or directories (Playwright, pytest, Vitest, Go, JUnit 5) to identify individual flaky test cases (`flakyCases`) and the top 10 slowest cases (`slowestCases`).
  - **Test pyramid health (`--pyramid` / MCP `pyramid`):** statically classifies test files and test cases across `unit`, `api`, `e2e`, and `perf` layers and warns on inverted pyramids ("ice-cream cones").
- **`qakit doctor --env` (`internal/doctor/env.go`):** verifies that every variable declared in `.env.example` (respecting standard dotenv inline `#` comments) has a non-empty value in the process environment or local `.env` without ever storing or printing secret values.
- **Aggregated SARIF & JUnit in `--recursive` mode (`internal/engine/recursive_reports.go`):** `audit --recursive --sarif`, `verify --recursive --junit/--sarif`, and `check --recursive --sarif/--junit` now emit a single monorepo-wide report with workspace-prefixed paths and gate names.
- **Three new attachable modules (14 total):**
  - `visual-regression` (`ai-overlay`, `web-e2e`): `qa-visual-regression` skill enforcing deterministic Playwright `toHaveScreenshot` checks + opt-in `tests/visual.spec.ts` starter.
  - `network-mocking` (all presets): `qa-network-mocking` skill for MSW / Playwright `page.route` / Python `respx` + starter helpers for `web-e2e`, `vitest`, and `python-pytest`.
  - `ci-diagnostics` (all presets): `qa-ci-diagnostics` skill for Playwright `trace: "retain-on-failure"`, console/pageerror guards, `X-Request-ID`/`traceparent` correlation, and PII scrubbing + starter helpers for `web-e2e`, `api-only`, and `python-pytest`.
- **Extended `test-data` & `bug-triage`:** `qa-test-data` now covers deterministic clock control (`page.clock`, `vi.useFakeTimers`, `freezegun`) and parallel worker isolation (`--workers > 1`); `qa-triage` and `qa-bug-triage` add the fail-closed **Bug vs. Spec/UI Change Gate** requiring production diff/spec proof before updating a failing test's assertions or selectors.

### Changed
- **Dedicated macOS CI workflow (`.github/workflows/ci-macos.yml`):** moved the `macos-latest` test job out of `ci.yml` into its own workflow so GitHub hosted macOS arm64 runner capacity shortages no longer block `CI` or `Release` (whose `darwin/amd64` and `darwin/arm64` binaries are cross-compiled on `ubuntu-latest`), while real macOS test failures still report on PRs and `main`.

## [1.6.1] — 2026-12-14

### Fixed
- **Ancestor `audit.exclude` entries are anchored at the manifest that declares them (`internal/manifest/inherit.go`):** with `"extends"`, a root entry such as `docs/legacy` used to be applied relative to the workspace, so it silently excluded `api/docs/legacy` instead of the root's `docs/legacy`. A multi-segment ancestor entry is now rebased onto the workspace — `api/gen` becomes `gen` for the `api` workspace, an entry covering the whole workspace (`packages/*`) becomes `*`, and an entry elsewhere in the monorepo (`web/dist`) no longer applies. Single-segment entries (`node_modules`, `*.gen.go`) keep matching names at any depth. `status --json` reports the rebased list in `inheritance.auditExclude`.
- **An `"extends"` chain longer than 16 links is refused** instead of being truncated silently, which dropped the farthest ancestors' gates and excludes without a word.
- **`"extends"` reaching a manifest at a filesystem root (`/`, `C:\`)** was rejected as "not a strict ancestor": the root path already ends with a separator, so no child matched.
- **`qakit status` printed a blank `verify gates from ,`** for an extending workspace whose chain defines no gates; the inheritance line now reads `(none)` for a missing source and lists each audit-exclude source directory once.

## [1.6.0] — 2026-12-14

### Added
- **Four more client adapters (`internal/adapter/`):** `zed`, `windsurf`, `cline`, and `aider`. `zed`, `windsurf`, and `cline` read `AGENTS.md` natively (Zed takes the first match of `.rules`/`.cursorrules`/`.windsurfrules`/`.clinerules`/`copilot-instructions.md`/`AGENT.md`/`AGENTS.md`/`CLAUDE.md`/`GEMINI.md`; Windsurf loads a root `AGENTS.md` as always-on context; Cline merges `.clinerules/` and `AGENTS.md`), so those adapters ship no client-specific rule file — a second copy would shadow or duplicate the single source and spend the client's context budget. Zed additionally gets the pipeline roles as invocable skills. `aider` has no `AGENTS.md` support, so it gets `CONVENTIONS.md` plus an unmanaged `.aider.conf.yml` whose `read:` list loads `AGENTS.md` and the conventions file into every session. `qakit doctor` gains `zed`, `windsurf`, and `aider` probes; Cline is an extension with no reliable CLI binary, so it is not probed.

- **`qakit quarantine` (`internal/cli/quarantine.go`, `internal/engine/quarantine.go`):** `list`, `add`, `remove`, and `prune` for `.qakit.quarantine.json`, so the time-bounded flaky-gate quarantine no longer has to be hand-edited. Entries go through the same structural rules `qakit verify` enforces, plus a past-date check, a duplicate-gate check, and a warning when `--gate` matches nothing `qakit verify` would run (a typo no longer quarantines nothing silently). Removing or pruning the last entry deletes the file so the change shows up as a deletion in review. The mutating subcommands refuse to run without a terminal unless `--yes` is passed — the command changes which quality gates can block a build — and it is deliberately absent from MCP, so an agent still cannot silence a gate on its own.
- **`--recursive` for `diff` and `report` (`internal/engine/recursive.go`):** the last two commands without monorepo support now aggregate the root and every workspace resolved like `status --recursive` does. `diff --recursive` exits clean even with drift — the entries themselves are the report, exactly like the single-repo preview — and a workspace that cannot load surfaces its own `error` entry instead of failing the run. `report --recursive` treats a workspace that never opted into recording as empty (`exists=false`), not an error. `remove` deliberately stays non-recursive.
- **`qakit_report` MCP tool (`internal/mcp/`):** a read-only (`readOnlyHint: true`) tool exposing the local run-history trends — pass rate, flaky/failed/quarantined gates, waiver trend — over `qakit report`'s engine, with the optional `last` window (validated to `1..500`). History is local and offline, and calling the tool never records anything, so an agent can finally see flake/quarantine trends without gaining any way to change QA guardrails.
- **Fuzz tests for the inheritance layer (`internal/manifest/inherit_fuzz_test.go`):** `FuzzResolveInheritance` drives the whole `extends` resolution with hostile link values — the contract holds for every input: the chain never escapes the workspace's ancestors, the verify source is always on the chain, and the exclude union stays deduplicated; `FuzzExtendsLoadValidation` pins the schema guard (`extends` on schemaVersion 1 is refused for every non-empty value, so an older binary can never silently run without inherited gates). The new tests raised `internal/manifest` to ~78% statement coverage.
- **The docs-contract suite pins the AGENTS.md adapter glossary:** `TestDocsListEveryAdapter` additionally asserts every compiled adapter appears in the glossary's backticked enumeration, the same one-line assertion that already guards the command list.
- **`verify --since <rev>` and `--shard i/n` (`internal/engine/verify/selection.go`):** CI can now split the gate list across parallel jobs — `--shard i/n` runs the gates at positions `(index mod n) == i-1`, so the union of shards 1..n is the full list with every gate on exactly one shard. `--since <rev>` runs only gates whose new optional `paths` globs match files changed relative to a git revision (gates without `paths` always run; `git diff` scope covers committed + uncommitted changes, and globs match paths relative to the workspace). `--since` is the canonical name — the same base-revision concept `audit`/`check` express — with `--changed` accepted as an alias. Both refuse to combine with `--gate` or `--record`, never write to `.qakit/history.jsonl` (a partial run must not enter the trends), and report `shard`/`skippedGates` in JSON so a green shard can never be read as a green suite. CLI-only, not exposed over MCP.
- **`verify --recursive --since <rev>`:** the two selections compose — the change set is resolved once at the root and each changed file belongs to its deepest workspace; a workspace runs only when it owns a change or a manifest it `extends` owns one, so a root change reaches every root-inheriting workspace while a change inside one workspace never wakes another. Untouched workspaces are reported explicitly (`"skipped": true` + note in JSON, `-> skipped:` in plain output) and never fail the aggregate.
- **`check --gate`/`--shard`/`--junit` and `--since` now scopes two stages (`internal/cli/check.go`, `internal/engine/check.go`):** `check` accepts the new verify flags, so a one-command CI pipeline can split gates across jobs (`--shard i/n`), run selected gates (`--gate`), and emit a JUnit report for the verify stage (`--junit <path>`). `check --since <ref>` now drives both stages: the audit (and ratchet base) only looks at changes since the ref, and the verify stage applies the same `paths` selection. `--record` refuses to combine with `--since` (a partial run must not enter the trends) and `--junit` is mutually exclusive with `--recursive`.
- **`report --summary <path>` / `--github-summary` (`internal/engine/report_markdown.go`):** the flaky/quarantine trends render as GitHub-Flavored Markdown — the same CI step-summary surface `qakit check` has — with pass-rate table, top flaky/failed/quarantined gates, waiver trend, and a recent-runs table. Mutually exclusive with `--recursive`; a repository without history renders an explicit "no local history" section instead of an error.
- **Monorepo config inheritance (`"extends"`, manifest schema v2):** a workspace manifest can point at a strict ancestor (typically `".."` for the monorepo root) instead of duplicating `verify.gates` and `audit.exclude`. The workspace's own gates win; with none of its own, `qakit verify` runs the nearest ancestor's verify block (the green-twice contract is unchanged, and MCP's committed-at-HEAD gate check applies to the manifest the gates were inherited from). `audit.exclude` is the deduplicated union of the whole chain. Provenance is explicit: `status --json` reports an `inheritance` block (`chain`, `verifyFrom`, `auditFrom`), and `verify --json` reports `gatesFrom`. `"extends"` requires `schemaVersion: 2` — an older binary refuses the manifest loudly instead of silently running without the inherited gates. Modules and adapters deliberately stay per-workspace (`qakit add`/`remove` mutate the workspace manifest).

### Fixed
- **`qakit sync` no longer drops hand-edited manifest policy (`internal/engine/reconcile.go`):** reconcile rebuilt `.qakit.json` field-by-field and silently dropped the `workspaces` globs (documented as "preserved by sync") — and would have dropped the new `extends` link the same way. Both now survive every sync, with a regression test pinning it.
- **Documentation caught up with the code:** the AGENTS.md adapter glossary listed 8 of 12 adapters (missing `zed`, `windsurf`, `cline`, `aider`), and `docs/ROADMAP.md` had no section for the released v1.5.0 or the in-progress v1.6.0 work (its release sections stopped at v1.4.1 and the mermaid diagram at v1.5.0). The glossary lists all 12 adapters (now pinned by the docs-contract test), and the roadmap carries the `v1.5.0 ✅` section, a `v1.6.0 🚧` section mirroring `[Unreleased]`, and a `V160` diagram node.

### Changed
- **Docs-contract suite generalized (`internal/engine/docs_consistency_test.go`):** besides adapters and versions it now pins the README preset table to `assets.AvailablePresets()`, the README module table to `assets.AvailableModules()`, and the AGENTS.md command enumeration to `cli.NewRootCmd()` — both directions, so a shipped preset/module/command without a doc row and a stale doc row without code both fail CI. The new tests caught real drift on their first run: README was missing the `contract-openapi`, `mutation`, and `flaky-quarantine` modules, and AGENTS.md was missing the `quarantine` command.
- **Per-package coverage floors in CI (`.github/workflows/ci.yml`):** the single global 80% average let one package erode while another over-performed (the CLI could slide to ~60% and still pass). The `Coverage floor` step now also enforces per-package floors — `internal/adapter ≥ 98`, `internal/engine/verify ≥ 90`, `internal/lockfile ≥ 89`, `internal/engine ≥ 82`, `internal/cli ≥ 74`, `internal/manifest ≥ 77` (the package carrying the `extends` inheritance logic) — computed from the same merged profile the global check reads, so it costs no extra test time. Raise the numbers, never lower them without a changelog note.
- **Preset matrix runs smoke; one job keeps the full green-twice pass:** `preset-matrix` now runs every preset's gates once (`verify --rounds 1 --fail-fast`) instead of twice — the smoke proves each preset's gates still execute. The deterministic twice-in-a-row flakiness contract stays in a single dedicated `preset-full` job scaffolding `web-e2e` (the heaviest runtime preset: Playwright suite against the CI fixture server) with the full `verify` green-twice run.

## [1.5.0] — 2026-12-14

### Added
- **`cursor` adapter (`internal/adapter/cursor.go`):** `AGENTS.md`, the shared `.agents/skills/`, and one `.cursor/agents/<role>.md` per pipeline role. Read-only roles get `readonly: true`, decided fail-closed from the role's `tools`/`disallowedTools`: an explicit allowlist stays read-only only when neither `Edit`, `Write`, nor `Bash` survives it.
- **`opencode` adapter (`internal/adapter/opencode.go`):** `AGENTS.md`, `.opencode/skills/`, and `.opencode/agents/<role>.md` with `mode: subagent`. Tool restrictions translate into a `permission` block: an allowlist becomes `"*": deny` plus `allow` entries (role names are mapped to OpenCode permission names, `Write` folding into `edit`), a denylist becomes `deny` entries, and roles with neither stay unrestricted.
- **`qakit doctor` checks the new clients (`internal/doctor/`):** `cursor` and `opencode` runtime entries with per-OS install instructions (`winget`/`brew`/`curl`, `npm install -g opencode-ai`), kept optional like the other AI CLIs.
- **`qakit init --install`:** runs `npm install` in the target directory once the scaffold is written, adds `npx playwright install chromium` for `web-e2e`, skips with a note when the preset ships no `package.json`, and never runs on `--dry-run`. `--recursive` honours it per workspace, and the interactive wizard offers it as a confirm for presets that ship a `package.json`.
- **Preset menus and clean-up scripts (`api-only`, `llm-evals`, `pact`, `perf-k6`, `qa-tooling`, `vitest`, `web-e2e`):** `scripts/menu.ts` (`npm run menu`) and `scripts/clean.ts` (`npm run clean`) with `tsx` as a devDependency, so every JS/TS preset starts with the same interactive entry point and artifact clean-up instead of a per-preset ad hoc script.
- **Complete `.gitignore` templates (`api-only`, `go-api`, `llm-evals`, `perf-k6`, `python-pytest`, `qa-tooling`, `vitest`, `web-e2e`):** each scaffold now ignores its own QA artifacts (`coverage.html`, `.qakit/`, `*.sarif`, `junit.xml`, per-runtime caches) instead of relying on contributors to add them.

### Changed
- **Docs list every adapter:** `README.md`, `docs/CONTRACTS.md` and `docs/ROADMAP.md` document `cursor` and `opencode` next to the existing clients, and `docs/ROADMAP.md` carries the `v1.4.0`–`v1.5.0` releases. A new test (`internal/engine/docs_consistency_test.go`) fails when an adapter is missing from those documents or when the sample manifests drift from the released version.
- **The repository's own linter is no longer skipped outside `go-api` (`internal/engine/verify/gates.go`):** any preset that ships code gates now gains `golangci-lint run ./...` when the repository has a `.golangci.yml` and the binary is on `PATH`, where previously only `go-api` did. A polyglot repository (a JS preset next to a Go service) runs the linter it committed instead of just the preset defaults. `python-pytest` keeps its ruff/mypy/pytest gates, and `ai-overlay` keeps declaring its gates explicitly in `.qakit.json` because it ships none.
- **CI enforces a coverage floor (`.github/workflows/ci.yml`):** the "green twice" test step now also writes `coverage.out`, and a follow-up step fails the build below **80%** total statement coverage. Because the profile rides on the run that already happens, the floor costs no extra CI time; it exists so a refactor cannot quietly drop the CLI and engine numbers again.

### Fixed
- **`qakit verify --recursive` no longer fails a workspace that has no gates (`internal/engine/recursive.go`, `internal/cli/verify.go`):** a monorepo root usually carries `ai-overlay`, which ships skills and roles rather than gates, and `RecursiveVerifyResult.Passed` required every workspace's `Result.Passed`. Since `verify` keeps `Passed: false` when nothing was configured (on purpose, so JSON consumers never read it as a success), every such monorepo failed with exit code 4 and the misleading `0 failing gate run(s)`, even when all real workspaces were green. The aggregate now fails only on a workspace error, failing gate, cancellation, fail-fast abort, or expired quarantine entry, and the recursive report prints `-> nothing verified: <note>` for a workspace that skipped verification, mirroring the single-repository `qakit verify` message.

### Security
- **`golang.org/x/text` bumped to `v0.45.0` (`go.mod`):** the indirect dependency (through `bubbletea` → `go-localereader`) carried `GO-2026-6629` and `GO-2026-5970` at `v0.23.0`. Neither was reachable from `qakit` code, so `govulncheck` already passed, but the advisories are now gone from the module graph instead of relying on reachability analysis. `golang.org/x/sync` follows to `v0.25.0`.

### Upgrade notes
- **`qakit verify --recursive` exit codes changed:** a monorepo whose root (or any workspace) preset configures no gates no longer fails the run with exit code 4. Pipelines that relied on that failure must assert on the per-workspace JSON (`workspaces[].verify.passed`, `note`, `rounds`) instead; a workspace that verified nothing is now skipped and reported as `-> nothing verified: <note>`.
- **`qakit verify` can run more gates than before:** with a `.golangci.yml` in the repository and `golangci-lint` on `PATH`, every preset that ships code gates now appends `golangci-lint run ./...`. Pre-push hooks run those gates, so make sure the linter is installed (or the config removed) on machines and CI jobs that push.
- **New adapters are opt-in per repository:** add `cursor` and/or `opencode` to `adapters` in `.qakit.json` and run `qakit sync` to generate `.cursor/agents/` or `.opencode/{skills,agents}/`. Nothing changes for repositories that keep their current adapter list.
- **Preset starters are repository-owned:** `scripts/menu.ts`, `scripts/clean.ts`, the new `.gitignore` entries, and the `tsx` devDependency are seeded only on a fresh `qakit init`; `qakit sync` leaves existing scaffolds untouched. Copy them from a new init to adopt them.

## [1.4.1] — 2026-12-13

### Added
- **`qakit doctor` checks the `qakit` binary itself (`internal/doctor/`):** a new `qakit` runtime entry, promoted to required when the `git-hooks` or `hooks` module is attached (those hooks call `qakit` from `PATH`) and reported as `[MISSING]` with install instructions instead of `[OPTIONAL]`. It stays optional otherwise, so `qakit doctor` / `qakit check` keep passing in repositories and CI jobs that run a local build not on `PATH`.

### Fixed
- **Hooks no longer skip the gates when `qakit` is missing (`assets/modules/`):** `.githooks/pre-commit` skipped the drift check, `.githooks/pre-push` and the `ai-overlay` Claude `Stop` hook (`qa-gates.sh`) printed a "not found in PATH, skipping" note and exited `0`, so a repository with hooks installed but without `qakit` on `PATH` enforced nothing while looking green. All three now fail closed with install instructions (`go install …`, Homebrew/Scoop/Winget manifests) and keep their existing human overrides — `QAKIT_GIT_HOOKS=0` for the Git hooks, `QAKIT_HOOK_GATES=0` for the Stop hook.
- **Hook regression tests (`assets/hook_scripts_test.go`):** run the embedded scripts under `bash` and assert that a missing binary blocks, that the documented override still passes, that a repo without `.qakit.json` stays a no-op, and that a present binary actually invokes `qakit verify` and propagates its exit code.
- **`llm-evals`: `.env` is no longer ignored:** `npm run eval:live` loads it before starting Vitest (variables already set in the environment win), while `npm test` stays offline and never reads it. `.env.example` no longer lists `EVAL_LIVE`, which only the `eval:live` script sets.
- **`perf-k6`: `.env` works within k6 constraints:** k6 never reads `.env`, so `npm run smoke` (also the `smoke` gate of `qakit verify`) is now a Node wrapper (`scripts/smoke.ts`) that forwards only `BASE_URL` from `.env`; `QAKIT_HEAVY_OK`, `PROFILE`, and `K6_*` in that file can never lift the kill switch or reshape the load. `npm run baseline:check` reads `K6_MAX_REGRESSION_RATIO` from `.env`. `config/env.ts` drops the unused `maxRegressionRatio` and is now what `k6/scenarios/checkout.ts` reads `PROFILE`/`BASE_URL` through.

### Changed
- **JS/TS preset `AGENTS.md` (`api-only`, `llm-evals`, `pact`, `perf-k6`, `qa-tooling`, `vitest`, `web-e2e`):** `@clack/prompts` (already a dependency) is the standard for menus and helper CLIs, with a flag for every prompt and no waiting for input without a TTY; `@faker-js/faker` with an explicit, printed seed is the standard for random data. `perf-k6` and the `qa-perf-k6` skill spell out that neither package (nor `dotenv`) can run inside k6.

### Upgrade notes
- After `qakit sync`, repositories with the `git-hooks` or `hooks` module block commits, pushes, and the `ai-overlay` Stop hook when `qakit` is not on `PATH` (previously they passed silently). Install `qakit` on every machine and CI job that runs these hooks, or bypass deliberately with `QAKIT_GIT_HOOKS=0` / `QAKIT_HOOK_GATES=0`.
- Starter files are repository-owned, so `qakit sync` does not rewrite existing `perf-k6` / `llm-evals` scaffolds; copy `scripts/smoke.ts`, `scripts/dotenv.ts`, the `smoke` script in `package.json`, and the `.env` loading in `scripts/eval-live.mjs` / `scripts/check-baseline.mjs` from a fresh `qakit init` if you want the new `.env` behavior.

## [1.4.0] — 2026-12-13

### Added
- **Monorepo support (`workspaces` in `.qakit.json` + `--recursive`):** the root manifest lists workspace globs (for example `["services/*", "packages/*"]`); without them, directories with their own `.qakit.json` are auto-discovered up to 3 levels deep (skipping hidden, `node_modules`, `vendor`, `dist`, `build`, `target`, `.venv`, `__pycache__`). `status`, `audit`, `verify`, and `check` accept `--recursive` and aggregate per-workspace results (`{"root", "workspaces": [...]}` in JSON, worst exit code wins). `sync --recursive` syncs each workspace with its own preset, modules, and adapters; `init --recursive` initializes only glob-matched directories without a `.qakit.json` and requires explicit globs. `check --recursive` does not support `--sarif`, `--summary`, or `--record`. Recursive mode is CLI-only (not exposed over MCP).

### Security
- **Workspaces never escape the repository through a symlinked directory (`internal/engine/workspaces.go`):** `filepath.Glob` follows symlinks on intermediate directories, and only the final path component was checked, so a root symlink `link -> /elsewhere` with `"workspaces": ["link/*"]` made `status`/`audit`/`verify`/`check --recursive` read, and `sync`/`init --recursive` write, outside the repository. Every component below the root is now checked; matches through a symlink are skipped.
- **Flaky-gate quarantine can no longer be used by an agent to silence a gate:**
  - `expires` in `.qakit.quarantine.json` may be at most 30 days ahead; a later date fails `qakit verify` (previously `2099-12-31` muted a gate indefinitely).
  - Over MCP, `qakit_verify` and `qakit_check` honor only quarantine entries committed at `HEAD` (`verify.ErrUncommittedQuarantine`), as they already did for custom `verify.gates`. Removing entries stays allowed. The CLI is unchanged.
  - `qakit audit --ratchet` reports a `ratchet-regression` when quarantine entries are added (a file missing at the base counts as empty) or an existing entry's `expires` is pushed later.
  - The `hooks` module's `protect-qa-config.sh` blocks agent file-edit tools from editing `.qakit.quarantine.json` and, unlike other configs, also from creating it.

### Fixed
- **`qakit init --recursive --json` always exited 0:** failed workspaces and conflicts were only counted when printing text. JSON output now exits `1` for failed workspaces and `3` for conflicts, the same as text output.
- **`qakit sync --recursive` reported a failed workspace as a conflict:** a workspace that could not be synced (for example an unreadable `.qakit.json`) exited `3` with advice to re-run with `--force`, which could not help. It now exits `1` and points to the per-workspace error; `RecursiveSyncResult.Conflicts()` counts only conflict-skipped files, and the new `Failed()` counts failed workspaces (also on `RecursiveInitResult`).
- **`qakit audit --ratchet` missed new waivers:** the base count was a raw `git grep "qakit-waiver:"` (it also matched string literals, docs comments, and expired or invalid waivers) while the current count came from the scanner, so the inflated base hid new waivers; in this repository about 26 could be added unnoticed. With `--since`, the current count was also cut down to changed lines. Both sides are now measured by the same scanner, with the same skip directories and excludes, over the whole tree.
- **This repository's own `qakit audit` failed in CI:** a platform skip in `internal/engine/workspaces_test.go` lacked the `qakit-waiver` comment every other symlink skip carries.

### Upgrade notes
- An existing `.qakit.quarantine.json` entry whose `expires` lies more than 30 days ahead now fails `qakit verify`; shorten it (and renew it later if the gate is still being stabilized).
- Agents calling `qakit_verify` over MCP need the quarantine file committed before its entries take effect.

## [1.3.0] — 2026-12-13

### Added
- **`qakit-optin` for configuration-gated skips:** `qakit-optin: env=VAR_A,VAR_B reason="..."` next to a skipped test accepts it without an expiry when the file reads every named variable; opt-ins are listed in `optIns` / `optedIn` (JSON, MCP), counted in the CLI summary, and reported as suppressed notes in SARIF. Invalid opt-ins (no reason, no env, unreferenced variable, or on a lint/type suppression) fail as invalid waivers.
- **Python environments (`internal/pyenv`):** `qakit verify`, the `hooks` Claude Code gate script, and the `ci-pipeline` workflow run ruff, mypy, and pytest through `uv run --frozen --all-extras` when `uv.lock` exists, `poetry run` with `poetry.lock`, otherwise `.venv`/`venv` (`python -m <tool>`), otherwise PATH — no activated virtualenv needed. `qakit doctor` knows `uv` and `poetry` and requires the one the project is locked with.
- **Python audit rules:** `qakit audit` now flags `pytest.mark.xfail` (also `pytestmark` and `pytest.param(..., marks=...)`), `pytest.xfail()`, `pytest.importorskip()`, `@unittest.expectedFailure`, `self.skipTest()`, `unittest.SkipTest` (skip-test), `# ruff: noqa`, `# flake8: noqa`, `# pylint: disable` (suppress-lint), and `# pyright: ignore`, `# mypy: ignore-errors`, `# mypy: disable-error-code` (suppress-type). `# type: ignore` stays suppress-lint so existing baselines keep matching.
- **Python stack detection:** `qakit init` also proposes `python-pytest` from `uv.lock`, `poetry.lock`, `Pipfile`, `setup.py`, `setup.cfg`, and `tox.ini`, and from `requirements*.txt` when `package.json` proposes nothing; every marker found is cited and the runner `qakit verify` will use is noted.
- **`python-pytest` scaffold:** `tests/conftest.py` (`make_client`, `anyio_backend`), `tests/http_mocks.py`, an async contract test (`httpx.AsyncClient` with anyio's pytest plugin, no extra dependency), `pytest-cov` with branch coverage and `fail_under = 85`, `xfail_strict = true`; the `qa-python-pytest` skill covers the environment runners, silent skips, async tests, fixture scope, hypothesis, and coverage.
- **`qakit audit --since <ref>` / `qakit_audit` `since`:** report only findings on lines changed since the merge base of `<ref>` and `HEAD`, including staged, unstaged, and untracked changes. An unknown ref (for example in a shallow CI clone) is an error, never a clean audit. Cannot be combined with `--write-baseline`.
- **`qakit doctor --fix` / MCP `qakit_doctor_fix`:** sets `git core.hooksPath=.githooks` when the `git-hooks` module is attached and adds missing `@AGENTS.md` references to `CLAUDE.md`/`GEMINI.md`. `qakit_doctor` stays read-only.
- **`qakit list --verbose` / `qakit_list` `verbose`:** per preset: files, skills, and required tools with minimum versions (same mapping as `qakit doctor`); per module: skills, agent roles, and managed and unmanaged files.
- **`env` in custom `verify.gates`:** extra `KEY=VALUE` entries for the gate process; malformed gates fail `qakit verify` (other commands still load the manifest).
- **`qakit overlay update --dry-run` / `--force` and warnings:** `overlay update` now supports `--dry-run` and `--force`, reports `warnings`, and reuses the freshly resolved checkout without double-cloning on cache fallback.
- **`qakit doctor` `[OUTDATED]` badge and overlay warnings:** installed tools older than `MinVersion` now render `[OUTDATED]` (instead of `[MISSING]`), and `doctor` warns about missing `AGENTS.md` references in `CLAUDE.md`, `GEMINI.md`, and `.github/copilot-instructions.md` before `--fix`.
- **`.venv/bin/python3` fallback (`internal/pyenv`):** Unix virtualenvs that only provide `bin/python3` are now detected automatically.
- **Config-protection hook & Antigravity `.agents/hooks.json` (`hooks` module):** new `protect-qa-config.sh` PreToolUse guard blocks agent edits to existing QA/linter configs (`.qakit.json`, `.qakit.audit-baseline.json`, `.qakit.overlay.lock`, `biome.json`, `.golangci.yml`, `ruff.toml`, `eslint.config.*`, etc.) with `QAKIT_CONFIG_EDIT_OK=1` and `QAKIT_DISABLED_HOOKS` opt-outs; `.agents/hooks.json` brings native PreToolUse hooks (`k6-kill-switch` + `config-protection`) to Antigravity alongside Claude Code and GitHub Copilot.
- **`qakit uninstall [--dry-run] [--force]`:** safely removes unmodified `managed: true` files, `.qakit.json`, and `.qakit.overlay.lock` (reporting conflicts with exit code `3` on locally edited managed files) while never deleting `AGENTS.md` or other `managed: false` overlays.
- **Target Acceptance reporting (`qa-quality-gates`, `qa-review`):** separates local verification from target-environment acceptance (`VERIFIED | FAILED | NOT PERFORMED | NOT APPLICABLE`) so passing local mocks is never reported as environment acceptance.
- **Lying-test & runner-weakening audit rules (`qakit audit`):** new rules `tautology-assert` (`expect(true).toBe(true)`, `assert True`), `empty-catch` (empty `catch {}` / `except ...: pass` in test files), `empty-test` (empty test bodies `() => {}` / `def test_x(): pass`), and `runner-weakening` (`--passWithNoTests`, `pytest -k "not ..."`, `--deselect` in configs/CI).
- **Quality gate ratchet (`qakit audit --ratchet` / MCP `qakit_audit` `ratchet`):** deterministically fails when coverage thresholds (`fail_under` in Python configs, `coverageThreshold`/`thresholds` in Vitest/Jest/package.json), `.qakit.audit-baseline.json` entry count, or active waiver count regress compared to `HEAD` (or `--since`).
- **Unified `qakit check` & MCP `qakit_check`:** runs `doctor`, `status`, `audit`, and `verify` in one pass with a unified exit code, JSON report, combined SARIF 2.1.0 (`--sarif`), and GitHub-Flavored Markdown summary (`--summary` / `--github-summary` for `$GITHUB_STEP_SUMMARY`).
- **`qakit explain [rule]` & MCP `qakit_explain`:** explains every `qakit audit` rule with rationale, before/after remediation examples, and valid `qakit-waiver` / `qakit-optin` syntax.
- **New read-only QA roles (`qa-flaky-hunter`, `qa-test-gap`):** core read-only roles (`disallowedTools: Edit, Write`) for diagnosing `flakyGates` via repeated/shuffled runs and finding untested production diff branches via `--since`.
- **Attachable module `test-data` (`qakit add test-data`):** adds the `qa-test-data` skill (stateless factories, deterministic uniqueness, zero shared mutable state) and starter factory helpers for `go-api`, `python-pytest`, `vitest`, and `web-e2e`.
- **Flaky gate quarantine (`flaky-quarantine` module + `.qakit.quarantine.json`):** time-bounded quarantine entries (`gate`, `owner`, `expires` `YYYY-MM-DD`, `reason`) let `qakit verify` keep executing quarantined gates without blocking the build while active, and fail the run once `expires` passes (`quarantinedGates` / `expiredQuarantine` in JSON and CLI summary).
- **Opt-in local telemetry (`.qakit/history.jsonl`) & `qakit report`:** `--record` on `verify`, `audit`, and `check` (auto-enabled once `.qakit/history.jsonl` exists; strictly local, zero network) logs run metrics; `qakit report [--last 20] [--json]` summarizes pass rate, top flaky/failed/quarantined gates, and waiver trends.
- **Offline `qakit upgrade --check` & `doctor` sync warning:** compares the running binary version against `.qakit.json` `qakitVersion` without network calls (`up-to-date`, `sync-recommended`, `binary-outdated`, `dev-build`; exit code `2` with `--check` when action is needed); `qakit doctor` now warns when `qakit sync` or a binary upgrade is recommended.
- **Attachable module `mutation` (`qakit add mutation`):** adds the `qa-mutation` skill for Stryker (JS/TS), mutmut (Python), and `gremlins`/`go-mutesting` (Go) plus starter configs (`stryker.config.json`, `mutmut_config.py`, `.gremlins.yml`) so `qa-review` can verify tests actually kill mutants.
- **Attachable module `contract-openapi` (`qakit add contract-openapi`):** adds the `qa-contract-openapi` skill for OpenAPI-driven planning (`qa-planner`) and schema verification (Schemathesis / Dredd), an `openapi.example.yaml` starter, and `qakit-optin`-guarded contract test templates for `python-pytest`, `vitest`, and `go-api`.
- **Early waiver-expiry warnings (`qakit audit --expiring-within <days>`):** reports active waivers expiring within the given window (e.g., `14d`) as non-blocking warnings in CLI output, JSON (`expiringSoon`/`expiringWaivers`), and SARIF (`level: "warning"`).
- **`qakit uninstall --clean-hooks`:** optionally strips qakit-managed `.claude/hooks/` entries from `.claude/settings.json` (preserving unrelated user hooks/settings) and unsets `git core.hooksPath=.githooks`.
- **`qakit overlay init <dir>`:** scaffolds a ready-to-use team overlay repository (`skills/`, `agents/`, `files/`, `managed/`, `README.md`, and `.github/workflows/validate-overlay.yml`).
- **Role `qa-security-auditor` (`+security-reg`), skill hardening, `setup-python@v6`, and Homebrew completions:** added read-only `qa-security-auditor` with Approval Gate; updated `qa-mcp-server`, `qa-git-hooks`, `.githooks/pre-commit` (`sk-proj-`/`sk-ant-`/`glpat-`/`npm_`), `qa-quality-gates`, `qa-python-pytest`, `qa-review`, `qa-writer`, and `qa-refactor`; upgraded `actions/setup-python` to `v6.3.0` (Node 24); wired `generate_completions_from_executable` into Homebrew formula generation.

### Fixed
- **Scaffolds pass their own `qakit audit`:** a fresh `security-reg` install failed the audit the `ci-pipeline` workflow runs (web-e2e 8, python-pytest 8, go-api 4 findings), and the `llm-evals` live run and `pact` provider verification relied on a scanner gap. Their configuration-gated skips now carry `qakit-optin` comments, and a regression test initializes every preset with every compatible module and requires a clean audit. This repository's CI now audits `assets/` too.
- **`qakit audit` JavaScript coverage:** `describe.skipIf`/`runIf`, `test.skipIf`, `t.skip()`, `this.skip()`, and a node:test `{ skip: ... }` option on a `test`/`it`/`describe`/`suite` call are reported as skip-test (`{ skip: false }` is not).
- **Security and correctness hardening:** fixed uncleaned relative-path symlink bypass in `safeJoin`, switched `assets/overlayFS` to kernel-confined `os.OpenRoot`, prevented silent overwrites when a file transitions from `managed: false` to `managed: true`, enforced fail-closed tool restrictions in Copilot/Vibe adapters, YAML-quoted special role skill descriptions, and added `tmp.Sync()` to `WriteFileAtomic`.
- **`qakit audit` scanner & reports:** switched exclusion globs to `path.Match` (Windows fix), matched lint/type suppressions and inline waivers in comments only (never inside string literals), added `f.Skip*`/`tb.Skip*`, JSX `{/* @ts-* */}`, and `- continue-on-error: true` rules, fixed JS regex literals, nested `${...}` template literals, and CRLF line continuations in `lexer.go`, avoided reading untracked files into memory in `--since`, failed on malformed `.qakit.json`, printed unbaselined findings on `--prune-baseline`, and removed a dead duplicate `pruneBaseline` block while making `--sarif` mutually exclusive with baseline writes/prunes.
- **`qakit verify` & overlay reliability:** added required `locations` to `verify --sarif` for GitHub Code Scanning, stripped OSC hyperlinks alongside CSI codes, reported `Rounds: 0` when cancelled before round 1, fixed the post-`cmd.Wait()` timeout race, fixed `overlay` default timeout / `refresh` approver / uppercase SHA / exact `RemoteHead` ref matching, and stopped corrupt `.qakit.overlay.lock` from blocking non-overlay repos.
- **CLI, Doctor, MCP, Packaging & CI:** exited non-zero when `doctor --fix` fails, deduplicated/validated `doctor --check`, stopped TUI from leaking CWD defaults into another directory or being bypassed by `--plain`/`--yes`, fixed JSON-RPC `null`/batch `-32600` and MCP `-32002` resource-not-found handling, shortened Homebrew `DefaultDescription` to <= 80 chars with explicit Linux amd64 guard, added Scoop `autoupdate.hash`, quoted Winget locale YAML fields, and added CI `concurrency`, `timeout-minutes`, and fixture server readiness checks.

### Upgrade notes
- Starter test files are repository-owned, so `qakit sync` does not rewrite them. In a project scaffolded earlier, `qakit audit` may now report the configuration-gated skips in `security-reg` tests, `tests/live.eval.test.ts` (llm-evals), or `tests/provider/health.verify.test.ts` (pact): add the matching `qakit-optin: env=... reason="..."` comment above each skip (see the current templates), or accept them once with `qakit audit --write-baseline`.

## [1.2.0] — 2026-12-12

### Added
- **Flaky gate detection in `qakit verify` / `qakit_verify`:** a gate that passes in one round and fails in the other is listed in `flakyGates` (JSON) and called out with a `Flaky:` summary line; `qa-quality-gates` tells agents to stabilize such tests instead of changing product logic.
- **`qakit audit` baseline for legacy repositories:** `--write-baseline` records current findings in `.qakit.audit-baseline.json` (matched by file, rule, and normalized line, not line numbers); later audits — CLI, MCP, hooks, CI — fail only on new findings and report fixed entries so the baseline shrinks. `--baseline <path>` / `--no-baseline` control it.
- **`qakit audit --sarif <path>`:** SARIF 2.1.0 report with findings as errors at file:line and active waivers / baselined findings as suppressed notes (owner, expiry, reason), written even when the audit fails.
- **`qakit` job in every `ci-pipeline` workflow:** all 10 preset workflows now run `qakit status` and `qakit audit` (previously only the default preset ran `qakit status`, and no workflow ran the audit).
- **Signed overlay commits (`overlayRequireSigned` in `.qakit.json`):** opt-in `git verify-commit` check (GPG or SSH signatures trusted by the local git config) on every remote overlay commit, including cache hits; unsigned or untrusted commits are never applied or cached.

- **Dogfooding and workflow linting:** this repository now passes its own `qakit audit` in CI (platform-specific skips carry waivers; `ci-pipeline` templates and the scanner's fixtures are excluded), and a new `actionlint` job checks this repository's workflows and every `ci-pipeline` template.
- **Opt-in code-scanning upload in `ci-pipeline`:** the `qakit` job writes `qakit-audit.sarif` and, when the repository variable `QAKIT_CODE_SCANNING=true` is set, uploads it with `github/codeql-action/upload-sarif` (pinned SHA, `security-events: write` on that job only, skipped for fork PRs) so audit findings appear as PR annotations.

- **`qakit_audit` `no_baseline` argument (MCP):** report every finding, ignoring `.qakit.audit-baseline.json`.

### Changed
- **`qakit_overlay_status` without an overlay (MCP):** returns `{"configured": false}` as a normal result instead of a tool error (results with an overlay carry `"configured": true`); the `qakit overlay status` CLI still exits with an error.
- **MCP `resources/templates/list`:** answered with an empty list instead of "method not found", so clients that always probe it stop logging errors.
- **Automatic plain output when stdout is not a terminal:** redirects, pipes, and CI logs get ASCII-only output without needing `--plain` or `NO_COLOR`.

### Security
- **Managed paths never follow symbolic links (`internal/engine/reconcile.go`):** `init`, `sync`, `add`, `remove`, `status`, and `diff` now refuse a symlink at any path component below the target directory. Previously a repository whose `.claude/` (or any parent of a managed file) was a symlink made `qakit` write and remove managed files outside the repository, and `status`/`diff` read the link target. The target directory itself may still be a symlink.
- **`qakit_verify` over MCP only runs committed custom gates (`internal/engine/verify/committed.go`):** custom `verify.gates` are arbitrary commands; an agent could edit `.qakit.json` and call `qakit_verify` to run them without the client's shell-permission prompt. The MCP tool now requires the gates to match `.qakit.json` at `HEAD` (`verify.ErrUncommittedGates` otherwise). Preset default gates and the `qakit verify` CLI are unchanged.

### Fixed
- **Emoji badge alignment in CLI tables (`internal/cli/format.go`):** table columns (`status`, `init`/`add`/`sync`/`remove`, `doctor`, `audit`, `verify`) are now padded by terminal display width (`uniseg.StringWidth`) instead of rune count, and badges that relied on a U+FE0F variation selector (rendered one or two columns depending on the terminal) were replaced with single-code-point wide emoji: `🟡 modified` / `🟡 conflict-skip` / `🟡 OPTIONAL`, `🔁 overwrite`, `⏩ skip-exists`, `🔒 skip-unmanaged`, `🚮 remove`, `🚫 invalid-waiver`, and the `--fail-fast` header `🛑`. `--plain`, `--json`, and `NO_COLOR` output is unchanged.

## [1.1.0] — 2026-12-12

### Added
- **Silent-skip & expiring waiver scanner (`qakit audit`, `qakit_audit`, `internal/engine/audit/`):** deterministic, offline scanner detecting undocumented test skips (`test.skip`, `it.only`, `describe.fixme`, `xit`, `t.Skip`, `@pytest.mark.skip`, `pytest.skip`), lint/type suppressions (`//nolint`, `eslint-disable`, `biome-ignore`, `@ts-expect-error`, `@ts-ignore`, `# noqa`, `# type: ignore`), and CI `continue-on-error: true`. Temporary suppressions require an adjacent `qakit-waiver: owner=@name expires=YYYY-MM-DD reason="..."` comment; missing, malformed, or expired waivers exit with code `2` (`ExitCodeDrift`). Supports `--dir`, `--exclude`, `--plain`, `--json`, `NO_COLOR`, and read-only MCP tool `qakit_audit`.
- **Wired `qakit audit` into `qa-review`, `qa-quality-gates`, and `git-hooks`:** `qa-review` now runs `qakit audit` / `qakit_audit` and blocks unwaived or expired skips, `qa-quality-gates` enforces the waiver rule, and `.githooks/pre-push` runs `qakit audit --plain` (opt-out via `QAKIT_AUDIT=0`) before `qakit verify --plain`.
- **GitHub Copilot hooks in `hooks` module (`.github/hooks/qakit.json`):** added managed Copilot hook config (`preToolUse` + `sessionEnd`) and dual-protocol support in `block-heavy-k6.sh` (parsing Copilot `toolName` + object/stringified `toolArgs` and emitting `{"permissionDecision":"deny",...}` on block).
- **Deterministic 6-category skill meta-evals (`assets/skill_evals_test.go`):** offline regression suite verifying all embedded skills and roles across *activation-positive* (metadata & context budget), *activation-negative/routing*, *collision*, *contract*, *safety* (read-only role enforcement & kill switches), and *persistence* (`AGENTS.md` precedence & unmanaged templates) on every `go test ./...`.

## [1.0.0] — 2026-12-12

### Added
- **`security-reg` support for `llm-evals` (`assets/modules/security-reg/presets/llm-evals/`):** added `tests/security-guardrails.eval.test.ts` (Vitest + Zod) with static secret scanning across `tests/` and `datasets/`, fail-closed output-schema & PII/canary guardrail checks, and an opt-in `QAKIT_SEC_LLM_URL` direct/indirect prompt-injection probe gated by `QAKIT_SEC_ALLOWLIST`, plus `QAKIT_SEC_*` env wiring in `ci-pipeline` for `llm-evals`.
- **`security-reg` support for `python-pytest` (`assets/modules/security-reg/presets/python-pytest/`):** added `tests/test_security_regression.py` (`pytest` + `httpx`, `mypy --strict` / `ruff` clean) with the `QAKIT_SEC_ALLOWLIST` origin kill switch, static secret scan, security-header check, and configurable BOLA/BFLA/Mass Assignment probes, plus `QAKIT_SEC_*` env wiring in `ci-pipeline` for `python-pytest`.
- **Offline `qakit_overlay_status` MCP tool (`internal/mcp/`):** exposes `.qakit.overlay.lock` pin and local cache inspection to MCP clients strictly offline (`readOnlyHint: true`, zero network fetches).
- **`v1.0.0` documentation (`docs/OVERLAYS.md`, `docs/CONTRACTS.md`):** team overlay authoring/pinning guide and formal stability contracts for CLI exit codes, `.qakit.json`, `.qakit.overlay.lock`, and `qakit mcp`.

### Changed
- **Tightened core and domain skills (`qa-review`, `qa-quality-gates`, `qa-planner`, `qa-security-reg`, `qa-web-e2e`, `qa-vitest`, `qa-api-testing`):** added Tier-1 "lying test" slop blocking in `qa-review`, evidence-only reporting rules in `qa-quality-gates`, diff-to-check change-relevance scoping in `qa-planner`, LLM guardrail & artifact PII-scrubbing rules in `qa-security-reg`/`qa-web-e2e`, and boundary-only mocking & timezone/clock pinning in `qa-vitest`/`qa-api-testing`.

### Fixed
- **Overlay caching, switching, update atomicity, and annotated tags (`internal/engine/`):** stage Git clones inside `CacheRoot()` so `RenameWithRetry` stays same-filesystem (avoiding `EXDEV` across `/tmp` and `~/.cache`); stop passing the old overlay's pinned commit when switching or clearing overlays via `qakit init --overlay`; reconcile before updating `.qakit.overlay.lock`/`.qakit.json` and pruning cache in `OverlayUpdate` (preserving the downgrade guard and atomic rollback on invalid overlays); peel annotated tag refs (`^{}`) in `RemoteHead`; set `GIT_TERMINAL_PROMPT=0` on all overlay Git invocations; reject empty/trailing-slash `.tmpl` overlay paths and enforce `safeJoin` in `computeDrift`.
- **Adapter, Verify, CLI, and MCP hardening:** respect individual `DisallowedTools` entries in the `copilot` adapter; distinguish caller context deadlines (`Cancelled: true`) from gate timeouts and bound `lineStreamer` memory in `qakit verify`; report cancelled runs in JUnit/SARIF and emit `resolvedVersion()` in SARIF; write interactive overlay approval prompts to stderr; keep `--plain` output strictly ASCII; guard nil `ExitError`/`ExitCodeOf`; validate `qakit_list` arguments, suppress post-cancellation `notifications/progress` frames, prevent `inflight` ID eviction races, and allow `server/discover` without `clientCapabilities` in `qakit mcp`.
- **CI, hooks, and documentation parity:** removed duplicate `setup-k6-action` in `perf-k6` CI and duplicate unpinned `govulncheck@latest` in `.github/workflows/ci.yml`, added `npm test` to `perf-k6` Claude Stop hook, aligned `EVAL_MIN_PASS_RATE=0.90` in `llm-evals/.env.example`, unified `node-version: "24"` across `ci-pipeline` workflows, and synced `README.md`, `docs/CONTRACTS.md`, `docs/ROADMAP.md`, `AGENTS.md`, and module docs.

## [0.10.0] — 2026-12-12

### Added
- **`python-pytest` preset (`assets/presets/python-pytest/`):** Python 3.11+ `pytest` + `ruff` + `mypy` (strict) + `httpx` API & contract testing scaffold (`qa-python-pytest` skill, `pyproject.toml`, typed `src/api_client.py`, offline `httpx.MockTransport` + `@pytest.mark.parametrize` contract tests), `ci-pipeline` GitHub Actions workflow, Claude `hooks` Stop gate, `qakit verify` gates (`ruff`, `mypy`, `pytest`), `qakit doctor` Python 3.11+ check, and `DetectStack` detection from `pyproject.toml` / `pytest.ini`.
- **`qakit overlay status [--check]` (`internal/cli/overlay.go`, `internal/engine/overlay_status.go`):** read-only inspection of the pinned overlay commit, lockfile timestamp, and local cache state. Offline by default; `--check` queries upstream via read-only `git ls-remote` (honouring `OverlayApprover` / `--yes`) and exits with code `2` when upstream has a newer commit without modifying `.qakit.overlay.lock` or any files.
- **`qakit doctor` `git-hooks` warning (`internal/doctor/doctor.go`):** warns (in CLI text, `--json`, and MCP `qakit_doctor`) when the `git-hooks` module is attached in `.qakit.json` inside a Git repository whose `core.hooksPath` is not set to `.githooks`.
- **Attachable `bug-triage` module (`assets/modules/bug-triage/`):** compatible with all presets; installs the read-only `qa-triage` root-cause analyst role (`disallowedTools: Edit, Write`), the `qa-bug-triage` 5-step RCA/bugfix workflow skill (`qa-triage` -> red-first regression test -> minimal fix -> `qakit verify` 2x -> `qa-review`), and an unmanaged `docs/bug-reports/TEMPLATE.md` RCA template. Attached to this repository via `qakit add bug-triage`, wired into `qa-workflow-routing`, and documented in `README.md`.
- **Vulnerability scanning in CI (`govulncheck`):** added `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` to `.github/workflows/ci.yml` (Linux job) and `AGENTS.md`.

### Changed
- **Modularized `internal/engine/` subpackages:** extracted `internal/engine/dirlock`, `internal/engine/overlay`, and `internal/engine/verify` with thin type-alias and function facades in `internal/engine` so `internal/cli` and `internal/mcp` keep their exact public API.

### Fixed
- **Local builds no longer write pseudo-versions into `.qakit.json` (`internal/cli/root.go`):** binaries built from a checkout without `-ldflags` reported Go build-info pseudo-versions such as `0.9.1-0.20261211231815-25c4295900e9+dirty`, which were recorded as `qakitVersion`, silently disabled the downgrade guard (non-numeric versions compare as equal), and made `ci-pipeline` pin a non-existent release. Pseudo-versions and `+dirty`/build-metadata versions are now reported as `dev`; tagged releases (including pre-release tags) are unchanged.
- **`dirlock` path-normalization test (`internal/engine/dirlock/dirlock_test.go`):** the equivalent path is now built without `filepath.Join`, so the test actually exercises normalization inside `Lock`.

## [0.9.1] — 2026-12-11

### Security
- **Overlay symlink escape fixed (`assets/overlay.go`):** overlays were read through `os.DirFS`, which follows symbolic links, so an overlay entry such as `files/leak.txt -> ~/.ssh/id_rsa` had the target's content copied into the bundle and written into the repository by `qakit init`/`qakit sync` — a hostile or compromised team overlay (cloned from Git, which restores symlinks by default on Linux and macOS) could exfiltrate local secrets into a commit. Overlay reads now go through a confined `fs.FS` that lstats every path component and rejects anything that is not a regular file or directory, including symlinked `skills/`, `agents/`, `files/` and `managed/` entries, nested symlinked directories, symlinked `SKILL.md`/agent files, and FIFOs, sockets or devices. A rejected overlay aborts before any file is written.

### Added
- **Regression tests (`assets/overlay_test.go`, `internal/engine/overlay_test.go`):** cover symlinked files, directories and top-level overlay subdirectories in all four overlay trees, the non-regular mode rejection, and an end-to-end `Init` case asserting the rejected overlay leaves the target repository untouched.

## [0.9.0] — 2026-12-11

### Added
- **Versioned Markdown test plan template (`docs/test-plans/TEMPLATE.md`):** shipped as an unmanaged core asset across all 9 presets (`assets/core/files/docs/test-plans/TEMPLATE.md`) with 1:1 scenario ID traceability (`CP-*`, `NB-*`, `SD-*`) across `qa-planner`, `qa-writer`, and `qa-review`.
- **Root `config/` folder across all 7 JS/TS presets:** added typed configuration modules (`config/env.ts` exposing an immutable `TestConfig` interface, pure `loadConfig(env)`, and frozen lazy `getConfig()` singleton, with Zod validation where available) in `web-e2e`, `api-only`, `perf-k6`, `pact`, and `llm-evals` plus `config/README.md` in `vitest` and `qa-tooling`, wired into `tsconfig.json` (`"config/**/*.ts"`), `playwright.config.ts`, `tests/health.api.test.ts`, and `tests/provider/health.verify.test.ts`.
- **JS/TS developer ergonomics (`scripts/`, `.env.example`, `npm-check-updates`, utilities):** ensured all 7 JS/TS presets ship a root `scripts/` directory, `deps:check` / `deps:update` / `deps:update:major` npm scripts (`npm-check-updates`), `.env.example` templates (with `!.env.example` exceptions in `.gitignore`), and `@clack/prompts`, `@faker-js/faker`, and `dotenv`.

### Changed
- **JS/TS preset dependencies updated to latest releases:** bumped `@pact-foundation/pact` (`^17.1.4`), `@playwright/test` (`^1.66.0`), `@types/k6` (`^2.4.1`), `@types/node` (`^26.6.12`), `typescript` (`^7.0.2`), `vitest` (`^5.1.2`), `zod` (`^4.6.7`), `@clack/prompts` (`^1.9.0`), `@faker-js/faker` (`^10.6.0`), and `dotenv` (`^18.0.10`).
- **Expanded `ux-wcag` (`qa-ux-wcag/SKILL.md`, `qa-ux-auditor.md`, `tests/a11y.spec.ts`):** added WCAG 2.2 manual criteria (`3.2.6`, `3.3.7`, `3.3.8`), ARIA pattern contracts, evidence-only `PASS / FAIL / NOT TESTED` scorecard with EAA (EN 301 549) / ADA / Section 508 mapping, WCAG 2.5.8 circle-to-circle spacing check between undersized targets, and `prefers-contrast: more` alongside `forcedColors: "active"`.
- **Tightened pipeline roles and domain skills:** added `Scope Rule` to `qa-refactor`, required `BEFORE`/`AFTER` snippets + closing summary verdict in `qa-review`, added per-tag thresholds/`abortOnFail` and `k6/ws` & `k6/browser` cleanup rules to `qa-perf-k6`, added Page Object vs Component separation, `test.describe` tagging, MCP DOM inspection, and Faker variable stability to `qa-web-e2e`, and added `Content-Type`, pagination/filtering/sorting, sensitive-field checks, and base+override factory rules to `qa-api-testing`.

## [0.8.1] — 2026-12-11

### Fixed
- **Cosign v3 bundle signing in `.github/workflows/release.yml`:** updated `cosign sign-blob` (required by `sigstore/cosign-installer@v4.1.4` / Cosign v3) to emit `--bundle checksums.txt.sigstore.json` and uploaded `dist/checksums.txt.sigstore.json` instead of deprecated `--output-signature` / `--output-certificate` files.
- **Workflow `if:` parsing in `.github/workflows/release.yml`:** removed `secrets.*` from step-level `if:` expressions for the optional Homebrew tap and Scoop bucket sync steps (checking token presence inside `run:` instead), guarded by a regression test in `internal/packaging/packaging_test.go`.

## [0.8.0] — 2026-12-11

### Added
- **Homebrew, Scoop & Winget release manifests (`internal/packaging/`):** pure-Go manifest generator (`internal/packaging/cmd/gen-manifests`) wired into `.github/workflows/release.yml` to publish `qakit.rb` (Homebrew macOS/Linux amd64/arm64), `qakit.json` (Scoop with `checkver`/`autoupdate`), and `qakit-winget-manifests.zip` (Winget Schema `1.10.0` portable installer) on every release directly from `checksums.txt`.
- **Optional tap & bucket sync in `release.yml`:** pushes updated manifests when `HOMEBREW_TAP_REPO`/`HOMEBREW_TAP_TOKEN` or `SCOOP_BUCKET_REPO`/`SCOOP_BUCKET_TOKEN` are configured, without blocking standard releases when unset.
- **Documentation (`README.md`, `docs/ROADMAP.md`):** added one-command **Installation** instructions for Homebrew, Scoop, Winget, and Go.

### Fixed
- **`ux-wcag` (`web-e2e` starter `tests/a11y.spec.ts`):** switched `item.el.innerText` to `item.el.textContent` to clear the Biome `2.6.10` `lint/performance/useDomNodeTextContent` warning.

## [0.7.1] — 2026-12-11

### Added
- **perf-k6: kill switch enforced per scenario:** `tests/scenarios-killswitch.test.ts` fails if any file in `k6/scenarios/` does not call `assertAgentLoadLimits(exec.test.options, __ENV)` in `setup()` — the shell hook stays a helper, the in-script limit is mandatory for every new scenario.

### Fixed
- **Preset Biome configs migrated to 2.6.10:** `biome migrate --write` bumped the `$schema` (and `rules.recommended` → `rules.preset`) in all seven preset `biome.json` files, and `@biomejs/biome` in their `package.json` went from `^2.4.12` to `^2.6.10`, so a fresh install no longer lints against a mismatched schema.
- **Windows CI flake fixed in `TestResolveOverlayDirClonesGitRepo`:** the test now points `TMP`/`TEMP`/`TMPDIR` at a private dir before counting `qakit-overlay-*` leftovers, so parallel `go test ./...` package binaries sharing `os.TempDir()` can no longer leak a clone into the count.

### Changed
- **Release CI:** bumped `sigstore/cosign-installer` (`#1`).
- **Docs & testability:** aligned `AGENTS.md`, `README.md`, and `docs/ROADMAP.md` with `v0.7.0`, and replaced the last package-level test `var`s in `internal/engine/verify.go` (`presetGates`, `lookPath`) with injectable fields on `VerifyOptions`.

## [0.7.0] — 2026-12-11

> Includes the batch previously labeled `[0.6.1]` below — that version was never tagged or released, so its entries ship here.

### Added
- **MCP protocol revision `2026-07-28`:** the stdio server now answers both protocol eras. Newest revision (stateless): `server/discover` advertises `supportedVersions` (newest first), `capabilities`, `instructions` and caching hints; every request carries `_meta["io.modelcontextprotocol/protocolVersion"]` plus `clientCapabilities`; every result carries `resultType`, catalog/resource results carry `ttlMs` + `cacheScope`, and results repeat `_meta["io.modelcontextprotocol/serverInfo"]`. Unknown revisions return `-32022` with the supported list, a stateless request without `clientCapabilities` returns `-32602`, and `ping` (removed by the revision) is only answered for legacy clients. `2025-11-25`, `2025-06-18` and `2025-03-26` clients keep the `initialize` handshake and the plain envelope.
- **MCP progress notifications:** `qakit_verify` streams `notifications/progress` for the `progressToken` in `_meta` — `total` = gates × 2 rounds, strictly increasing values (plan `0`, then `n+0.5` on gate start and `n+1` on finish), one human-readable message per event, and none after the call returns. A new `VerifyHooks.OnPlan` callback supplies the resolved gate list so the total is known before the first gate runs.
- **MCP cancellation and a non-blocking server:** requests are dispatched concurrently behind a serialized writer, so `qakit_verify` no longer blocks the connection — `tools/list`, `ping` (legacy) and, crucially, `notifications/cancelled` are served while it runs. `notifications/cancelled {requestId}` cancels that request's context, kills the running gate's process tree (whole-tree kill, bounded by the existing gate timeout), skips the remaining gates and suppresses the response, as the protocol requires. `engine.VerifyOptions.Context` plus `VerifyResult.Cancelled` / `GateRun.Cancelled` expose the same behaviour to the engine's callers, so a cancelled run is reported as `cancelled: true` with an explicit note and never as green. Responses may now arrive out of order (JSON-RPC allows it), so dependent calls must await the response they depend on.
- **`llm-evals` is a real evaluation harness now:** `src/providers/` puts one `Provider` interface over three adapters — OpenAI-compatible (`/chat/completions`, so OpenAI, Mistral, Azure, Ollama, vLLM and gateways all work through `EVAL_API_BASE_URL`), Anthropic (`/messages`, system prompt separated, typed content blocks joined) and the legacy custom target (`POST {id, input} -> {text}` via `EVAL_TARGET_URL`). The shared HTTP layer enforces a hard timeout (`EVAL_TIMEOUT_MS` — a timeout is a latency verdict, never retried) and bounded retries (`EVAL_MAX_RETRIES`, only 408/425/429/5xx), and a 401/403/404 aborts the dataset instead of paying for identical failures. Configuration errors name the offending variable and fail before the first request.
- **Explicit quality thresholds instead of a hardcoded assertion:** `src/scoring/thresholds.ts` gates each run on `EVAL_MIN_PASS_RATE` (default 0.9), `EVAL_MIN_MEAN_SCORE` (default 0.8) and an optional `EVAL_MAX_P95_LATENCY_MS`, while every dataset case can set its own `minScore` (0..1) because checks are scored, not just counted. A miss fails the run and names both the measured and the required number; an out-of-range value is rejected instead of silently clamped.
- **Evaluation report:** `eval-report.json` (schema-versioned: provider/model, dataset, duration, summary with pass rate, mean score, p95 latency and token usage, thresholds, verdict, per-case checks and reasons) plus `eval-report.md` (verdict, threshold failures, case table, failing answers) and a one-line-per-case console summary. Credentials never reach the report and answers are truncated.
- **`npm run eval:live`:** cross-platform entry point (`scripts/eval-live.mjs`, no `cross-env` dependency; launches vitest through `node` because `spawnSync("npx.cmd")` returns EINVAL on Windows) for the opt-in live suite, while `npm test` stays offline and key-free.
- **CI proves the live chain:** the llm-evals job now runs `npm run eval:live` against a local fake OpenAI-compatible endpoint (no key, no network), so provider adapter, grading, thresholds and report are exercised on every build; `TestCIWorkflowCoversProbesAndPhase5Presets` fails if that step disappears.
- **Stack detection in `qakit init` (now suggest-only, see Fixed below):** without `--preset`, init reports the preset the repository itself points at — `playwright.config.*` → `web-e2e`, `go.mod` → `go-api`, then `package.json` tooling (pact, k6, eval datasets, `@playwright/test`, TypeScript bin, vitest, `node --test`/zod) — and prints the evidence (`detected go-api from go.mod`) instead of silently installing `ai-overlay`. Works in the flag-first CLI, the TUI (the detected option is preselected), `--json` (`detected` + `detection.signals`/`notes`) and MCP (`qakit_init.detect`, default true). An existing `.qakit.json` and an explicit `--preset` both win over detection; `--no-detect` restores the `ai-overlay` default. Detection reads a handful of known paths, so `node_modules` is never walked.
- **`qakit verify` ergonomics:** gate output now streams live to stderr together with a `run` / `pass` / `FAIL` badge per gate (stdout stays a clean result table or pure `--json`), `--fail-fast` stops at the first failing run and reports `aborted: true` instead of implying the remaining gates passed, and `--gate <name>` (repeatable) narrows the run to named gates while rejecting typos with the available gate list. `--junit <path>` and `--sarif <path>` write CI reports — JUnit XML with one `<testsuite>` per round and one `<testcase>` per gate run (failure body carries the captured output, ANSI/control characters stripped) and SARIF 2.1.0 with one rule per gate and one `error` result per failing run. Reports are written before the exit code is decided; a gate-less repository writes none.
- **MCP `qakit_verify`** accepts `fail_fast` and `gates`, so an agent can debug a single gate without re-running the whole suite.
- **CI preset matrix (`preset-matrix` job):** every embedded preset (`ai-overlay`, `api-only`, `go-api`, `llm-evals`, `pact`, `perf-k6`, `qa-tooling`, `vitest`, `web-e2e`) now goes through one contract — `qakit init --preset`, then `npm install` (skipped when the preset ships no `package.json`), then `qakit verify`, which runs the preset's own gates twice. A single fixture server serves the gates that need a live target (`/health` for api-only, a JSON user for the k6 scenario, an HTML page for Playwright); `ai-overlay` must report "nothing was verified" rather than a green run. `internal/cli/doctor_test.go` (`TestCIWorkflowPresetMatrixCoversEveryPreset`) fails when a preset is missing from the matrix.
- **Overlay lockfile (`.qakit.overlay.lock`):** a remote team overlay is pinned to an exact commit SHA in a committed lockfile next to `.qakit.json` (`internal/lockfile`). The lockfile wins over the manifest `overlay_commit` field (fallback for older repos), so `status`, `diff`, `sync`, `add`, `remove`, and the git hooks resolve the same commit deterministically.
- **`qakit overlay update`:** explicitly fetches the current upstream commit, moves the pin in the lockfile + manifest, prunes stale cached clones for that source, and re-syncs managed files to the new overlay content (`--plain`/`--json` supported). It is the only operation that moves the pin.
- Overlay cache is now keyed by `(source, commit)` (`sha256(source@commit)`) with a `qakit-overlay-source` marker inside each clone, so a pinned commit is reused offline and multiple pins cannot collide. `--overlay none` removes the lockfile.
- Tests: `internal/lockfile` round-trip/validation, engine lockfile pin + offline status + pin move/prune + local overlay + clear + approver tests, and CLI `overlay update` registration/local/json tests.

### Fixed
- `qa-tooling` scaffold: `src/bin.ts` and `src/cli.ts` use `.ts` import specifiers (Node's type stripping cannot resolve `./cli.js`), `tsconfig.json` enables `allowImportingTsExtensions`, and `tests/bin.test.ts` feeds stdin through `spawn` instead of the unsupported `execFile({ input })` option — `node src/bin.ts` and the test file are runnable again.
- `llm-evals` scaffold: the live runner moved to `src/graders/live.ts` (biome `noExportsInTest`) and accepts `Pick<EvalCase, "id" | "input">`, so the `EVAL_LIVE` tests typecheck and lint clean.

- **Fuzz tests (Go `testing.F`):** `FuzzSafeJoin` (manifest path traversal on write/delete), `FuzzValidateOverlayRef` + `FuzzSplitOverlayRef` (git option injection like `--upload-pack`), `FuzzValidOverlayName` + `FuzzOverlaySkillName` (overlay frontmatter path traversal), `FuzzBlockHeavyK6Command` + `FuzzBlockHeavyK6RawJSON` (k6 kill-switch command parser: exit-code protocol and allowlist oracle).
- **Regression tests:** doctor report badge via `Satisfied()` (`internal/cli/doctor_test.go`), CI workflow meta-test (security-probe env wiring, Phase 5 preset steps, `EVAL_LIVE` guard, qa-tooling `bin`, kill-switch payloads), api-only `tests/error-contract.api.test.ts` (RFC 7807 via `getRaw`, `redirect: "manual"`), go-api `TestSecurityRedirectNotFollowed` (httptest), web-e2e redirect probe (`maxRedirects: 0` + CI fixture `/redirect-outside`), llm-evals live-runner tests (`EVAL_TARGET_URL` required and used), qa-tooling `tests/bin.test.ts` (`src/bin.ts` entry point).
- **qa-tooling scaffold builds to JS:** `package.json` `bin` now points at `dist/bin.js` (Node cannot execute TypeScript from `node_modules`), `tsconfig.build.json` compiles `src/` to `dist/` with `rewriteRelativeImportExtensions`, `npm run build` runs via the `prepare` hook, `files: ["dist"]` ships the build, and the preset CI plus `ci.yml` smoke-test the compiled bin.
- **`qakit verify` honours Ctrl-C/SIGTERM:** the CLI passes a `signal.NotifyContext` as `VerifyOptions.Context`, so cancelling kills the running gate's process tree and exits `130` with a `cancelled` result instead of a stale verdict.
- **perf-k6 kill switch moved in-script (authoritative):** `k6/profiles.ts` gains `assertAgentLoadLimits` — k6 exposes `--vus` as `K6_VUS`, so `k6 run --vus 500 x.ts`, `npm run smoke -- --vus 500`, `yarn smoke --vus 500` and `$env:K6_VUS=500; npm run smoke` are all refused inside the k6 process without `QAKIT_HEAVY_OK=1`; `checkout.ts` calls it and the new `npm test` gate (`tests/profiles.test.ts`, node:test) covers it.

### Fixed
- **Overlay pin is authoritative again:** on a cache miss `resolveOverlayDirPinned` now fetches and checks out the lockfile-pinned SHA instead of silently using the branch HEAD — a plain `qakit sync`/`status` can no longer move `.qakit.overlay.lock`; an unreachable pinned commit is an error, not an upgrade.
- **Overlay cache is actually created:** the parent cache directories are `MkdirAll`-ed before the atomic rename, so the first clone is persisted instead of every command falling back to a temp clone.
- **Remote overlays work in CI/hooks:** approval is now enforced only when a network fetch is actually needed — a warm cache at the pinned commit resolves offline with no prompt; non-interactive fetches without consent are refused with the message on stderr (so `--json` stdout stays clean), and a new `--yes` flag approves fetches in CI/hooks. MCP tool calls remain explicit consent.
- `go.mod` bumped to Go 1.27.5 (govulncheck GO-2026-7038 in 1.27.4).
- **llm-evals Anthropic adapter:** `temperature` is only sent when `EVAL_TEMPERATURE` is set (current Claude models reject an explicit `temperature: 0` with HTTP 400), and the default `EVAL_MAX_TOKENS` rose from 512 to 4096 because Anthropic counts thinking tokens against `max_tokens`.
- **Stack detection only suggests now:** `qakit init` on a fresh repository keeps the `ai-overlay` default and reports the detected preset (`detection` in JSON, suggestion line in plain output) instead of installing its starter files — a bare `go.mod` no longer drops `internal/api/handler.go` into a plain Go CLI, and a vitest project no longer gets `src/pricing.ts` that breaks `verify`. Install the suggested preset explicitly with `--preset`.
- **Per-directory mutex in the engine:** all workflows (`init`/`sync`/`add`/`remove`/`status`/`diff`/`verify`/`overlay update`) serialize per target directory, so concurrent MCP tool calls can no longer lose a `.qakit.json` write (two parallel `qakit_add` used to race).
- **Overlay pin injection closed:** `pinnedOverlayCommit` validates the manifest `overlay_commit` with `lockfile.ValidCommit` (an option like `--upload-pack=<cmd>` yields no pin), `resolveOverlayDirPinned` re-validates the pin and passes it to `git fetch` after `--`, so a tampered `.qakit.json` can no longer execute a command via `overlay: "./.git"`.
- **MCP never fetches new overlay sources:** all MCP tool calls pass a denying overlay approver — a warm cache at the lockfile-pinned commit still resolves offline, anything that would clone is refused (a human runs `qakit init`/`overlay update` in a terminal).
- **k6 kill switch reads resolved options:** `checkout.ts` `setup()` now enforces the VU cap via `exec.test.options` (CLI `--vus`/`--stage` do NOT surface as `K6_VUS` env vars), so `--vus 3`, `--stage 2s:3` and `K6_STAGES=2s:3` are blocked too; `block-heavy-k6.sh` again fast-blocks wrapper encodings (`timeout 60 k6 ...`, `pnpm k6 ...`, `npm exec k6 ...`, `if ...; then k6 ...; fi`) while allowing env-prefixed non-k6 commands (`CI=1 npm test`).
- **qa-tooling ships runtime deps:** `zod` moved from devDependencies to dependencies, and CI installs the `npm pack` tarball into an empty project and runs the bin from `node_modules/.bin`.
- **`qakit verify` no longer holds the per-directory mutex during gate execution** — only the manifest read is locked, so concurrent `qakit_status` MCP calls are not blocked for the whole run.
- **k6 kill switch reads `options.scenarios`:** k6 2.x nests the effective load in `options.scenarios.*` (`vus`/`startVUs`/`maxVUs`/`preAllocatedVUs`/`stages[].target`), not top-level `options.vus`/`options.stages`; `assertAgentLoadLimits(exec.test.options, __ENV)` in `setup()` now checks all of them plus duration (≤5m) and iterations (≤1000), so `--vus 3`, `--stage 2s:3`, `K6_STAGES=2s:3` and `--vus 1 --duration 10h` are rejected. The preset CI runs a real `k6 run --vus 3` that must fail with the KILL SWITCH message. Hook: `npm -s run smoke -- --vus 500` (short flags before `run`) is blocked again.
- **Broken overlay lockfile is an error, not a silent skip:** `pinnedOverlayCommit` propagates lockfile parse/validation errors (with a repair hint — remove `.qakit.overlay.lock`, then `overlay update`) instead of falling back to the latest overlay version without a trace.
- **k6 kill switch polish:** stage durations now sum (`--stage 200s:1 --stage 200s:1` = 400s > 300s limit is blocked), the KILL SWITCH message names only the exceeded limits, `parseDurationS` uses `matchAll` (Biome-clean), and qakit's own `k6 runtime` CI job runs a real `k6 run --vus 3` that must fail.
- `block-heavy-k6.sh` is now a head-based helper instead of a token scanner: only segments headed by a k6 executor (k6/npm/yarn/pnpm or a wrapper) are inspected, so `cd k6`, `git add k6`, `grep -rn k6 docs` and `git commit -m "fix k6 thresholds"` no longer false-positive, while `npm run --silent smoke -- --vus 500`, `yarn smoke --vus 500`, `$env:K6_VUS=500; npm run smoke` and `export PROFILE=load && npm run smoke` are blocked (the real limit is enforced in the k6 script itself).
- `block-heavy-k6.sh`: leading env assignments before `npm run smoke` (`K6_VUS=500 npm run smoke`, `PROFILE=load npm run smoke`) no longer bypass the smoke-only allowlist; container image references like `grafana/k6` no longer false-positive the kill switch.

## [0.6.0] — Phase 5 domain presets: vitest, pact, llm-evals, and qa-tooling

### Added
- **`vitest` preset (`qa-vitest`):** Vitest + TypeScript + Biome unit and integration testing scaffold with `restoreMocks`/`clearMocks`/`unstubGlobals` isolation and table-driven `test.each` boundary starter (`src/pricing.ts`, `tests/pricing.test.ts`).
- **`pact` preset (`qa-pact`):** Consumer-Driven Contract Testing scaffold with Pact V3 + Vitest (`src/client.ts`, `tests/consumer/health.pact.test.ts` using `MatchersV3`, and `tests/provider/health.verify.test.ts` gated on `PROVIDER_BASE_URL`).
- **`llm-evals` preset (`qa-llm-evals`):** Prompt, agent, and RAG evaluation suite with versioned JSONL golden datasets (`datasets/smoke.jsonl`), Tier-1 offline deterministic graders (`src/graders/deterministic.ts`), and Tier-2 calibrated rubric contract (`src/graders/rubric.ts`, live calls gated behind `EVAL_LIVE=1`).
- **`qa-tooling` preset (`qa-qa-tooling`):** Internal QA CLI and test-harness scaffold with pure Zod-validated core (`src/core/report.ts`), flag-first `--json` CLI returning explicit exit codes (`0`/`1`/`2`), and in-process Vitest tests (`tests/cli.test.ts`).
- Full integration across `qakit list`, interactive TUI, MCP server, `qakit doctor` (Node 18+ requirement), `qakit verify` (`npm run lint`, `npm run typecheck`, `npm test`), `ci-pipeline` GitHub Actions workflows, and `hooks` Stop gates (with `EVAL_LIVE=0` enforced for `llm-evals`).

## [0.5.1] — WCAG 2.2 starter checks, first-run storageState fix, Windows atomic rename retry, and internal cleanup

### Added
- `ux-wcag` (`web-e2e` starter `tests/a11y.spec.ts`): multi-route coverage via `QAKIT_A11Y_ROUTES`, deterministic Focus Not Obscured check (WCAG 2.4.11 via `document.elementFromPoint`), minimum `24x24` CSS px Target Size / spacing check (WCAG 2.5.8), and `src/fixtures/test.js` integration so accessibility specs also fail on uncaught `pageerror` and unexpected `5xx`.
- `git-hooks` (`pre-commit`): expanded staged secret detection to cover `github_pat_`, `AIza...`, `sk_live_`/`sk_test_`, and `xox[baprs]-` tokens alongside AWS, GitHub classic, and private key patterns.
- Tests: expanded unit test coverage across `assets` (overlay loading), `internal/cli` (`verify`, TUI catalog labels), `internal/doctor` (real subprocess probes & timeouts), `internal/engine` (`diff` & Git overlay cloning), `internal/manifest` (atomic rename retry), and `internal/mcp`.

### Fixed
- `web-e2e` (`playwright.config.ts`): enable `storageState` on the first run whenever `AUTH_API_URL`, `AUTH_USER_EMAIL`, and `AUTH_USER_PASSWORD` are set (previously `fs.existsSync(".auth/user.json")` ran before the `setup` project created the file).
- `ux-wcag` (`qa-ux-auditor.md`): aligned agent role description, mission, and severity criteria with WCAG 2.2 AA.
- `internal/manifest`: retry `os.Rename` on transient Windows sharing/access-denied errors (`renameWithRetry`) in `WriteFileAtomic`.

### Changed
- `internal/cli/tui.go`: derive preset, module, and adapter labels directly from `engine.List()` and `assets.LoadModuleInfo()` (single source of truth instead of duplicated `switch` tables).
- `internal/doctor`, `internal/engine`: replace mutable package-level test `var`s (`probeTimeout`, `probeMCP`, `probeVersion`, `maxLCSCells`, `overlayGitTimeout`) with injectable options/parameters.
- `internal/mcp`: split tool JSON schema declarations (`tool_schemas.go`) from `callTool` handlers (`tools.go`).

## [0.5.0] — Deeper domain skills, Biome linting, WCAG 2.2 AA, and expanded security probes

### Added
- `web-e2e` (`qa-web-e2e`): API `storageState` auth setup (`tests/auth.setup.ts`, `.auth/` gitignored), extended Playwright fixture (`src/fixtures/test.ts`) failing on uncaught `pageerror` and unexpected HTTP `5xx`, `video: "retain-on-failure"`, Biome linting (`biome.json`, `npm run lint`), and 3rd-party network stubbing rules.
- `api-only` (`qa-api-testing`): RFC 7807 `ProblemDetailsSchema` (`src/schemas/error.schema.ts`), lightweight OpenAPI path-drift checker (`scripts/openapi-drift.ts`, `npm run openapi:check`), idempotency/concurrency (`Idempotency-Key`, `ETag`/`If-Match`) rules, and Biome linting (`biome.json`, `npm run lint`).
- `perf-k6` (`qa-perf-k6`): `setup()`/`teardown()` data budget pattern, business payload assertions in `check()`, `handleSummary` JSON metrics export (`k6-summary.json`) with CI baseline regression checker (`scripts/check-baseline.mjs`, `npm run baseline:check`), and Biome linting.
- `go-api` (`qa-go-api`): `t.Context()` + explicit `http.Client.Timeout` in starter tests, `FuzzHealthResponseDecode` (`testing.F`) and `BenchmarkHealthEndpoint` (`testing.B`), plus automatic `golangci-lint run ./...` gate in `qakit verify` when `.golangci.yml` and `golangci-lint` are present.
- `security-reg` (`qa-security-reg`): CORS reflection check (`Origin` + `Access-Control-Allow-Credentials`), deterministic secret-pattern hygiene test over test files, and configurable probes for JWT `alg:none` (`QAKIT_SEC_JWT_URL`), SSRF (`QAKIT_SEC_SSRF_URL`), and Rate Limiting (`QAKIT_SEC_RATELIMIT_URL`). Also fixed `https:` protocol validation in `web-e2e` security spec.
- `ux-wcag` (`qa-ux-wcag`): upgraded to WCAG 2.2 AA (`wcag22aa`), added 320px viewport reflow test (WCAG 1.4.10) and `forcedColors: "active"` high-contrast axe test, plus target size (`24x24` px) and Focus Not Obscured constraints.
- `qakit verify`, `ci-pipeline`, and `hooks`: added `npm run lint` (Biome) ahead of `typecheck` for `web-e2e`, `api-only`, and `perf-k6`.
- Configurable `verify.gates` in `.qakit.json`: repositories (including `ai-overlay` and custom stacks) can declare `"verify": { "gates": [{ "name": "...", "command": [...] }] }` executed by both `qakit verify` and the `ai-overlay` Stop hook, preserved across `sync`/`add`/`remove`.
- External team overlay (`--overlay <path-or-git>` on `qakit init` and `qakit_init` MCP tool): layers team `skills/`, `agents/`, `files/`, and `managed/` from a local directory or Git URL (`#ref` supported) on top of built-in `core/`, tracked in `.qakit.json` with SHA-256 (`--overlay none` clears it).
- New `git-hooks` module (`qakit add git-hooks`): client-agnostic `.githooks/pre-commit` (secret scan + `qakit status`) and `.githooks/pre-push` (`qakit verify`) with executable permissions (`0755`) and `qa-git-hooks` skill forbidding `--no-verify`.

## [0.4.12] — CI-gated release fix, race-free verify tree kill, and shell-aware k6 kill switch

### Fixed
- Release workflow (`.github/workflows/release.yml`): wait for the `CI`
  workflow via `actions/runs?head_sha=<sha>` (`actions: read`) instead of
  `commits/<sha>/check-suites` (which has no `.name` field and would always
  time out).
- `qakit verify`: start the gate command before spawning the timeout watcher
  (eliminating a `cmd.Process` data race) and track the Windows process tree
  via a Win32 Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) with `taskkill`
  fallback, fixing orphaned grandchildren in `TestVerifyGateTimesOut` on
  Windows.
- hooks (PreToolUse): `block-heavy-k6.sh` now disables globbing (`set -f`),
  splits shell chains (`&&`, `||`, `;`, `|`, `&`, newlines) with proper quote
  unwrapping, and inspects every segment (blocking bypasses via `cd . && k6 ...`,
  `env K6_VUS=500 k6 ...`, `npx k6 ...`, `bash -c "k6 ..."`, and
  `npm run smoke -- --vus 500`, while allowing quoted `k6 run -e "PROFILE=smoke"`
  and `cd perf && npm run smoke`).
- Documentation: updated `AGENTS.md` (added `verify`/`Verify`) and `README.md`
  (documented `qakit doctor --dir`, `copilot`, `golangci-lint`, and
  `qakit init --go-module`).

## [0.4.11] — k6 kill switch as an allowlist; verify no-gates JSON is honest

### Changed
- hooks (PreToolUse): `block-heavy-k6.sh` is now an allowlist on the
  `tool_input.command` field instead of regex blocklists: only `npm run smoke`
  or `k6 run [-e PROFILE=smoke] <script>` with no extra flags/env/stages pass.
  Other `npm run <script>` commands are checked against `package.json` and
  blocked when the script invokes k6; k6 MCP tool calls (no command field) are
  blocked for agents. This closes the bypasses (`--stage 1m:500`, `K6_VUS=500`,
  `--vus 5 --vus 500`, MCP `vus: 500`) and the false alarms (`docker run -u
  1000 grafana/k6`, `curl -u 5000` in a `k6-*` directory — only the command
  field is inspected, never cwd). Inline `QAKIT_HEAVY_OK=1` stays blocked.
- `qakit verify`: a preset without gates (ai-overlay) now reports
  `passed: false` with `rounds: 0` and the note in JSON, so an MCP agent cannot
  read it as a success. The CLI still exits 0 (nothing ran, nothing failed) and
  prints "No gates executed — nothing was verified"; exit code 4 is reserved
  for gates that actually ran and failed.

## [0.4.10] — real process-tree timeout, downgrade guard for add/remove, CI-gated releases

### Fixed
- `qakit verify`: the per-gate timeout now kills the whole process tree
  (process group on Unix, `taskkill /T /F` on Windows) and `cmd.WaitDelay`
  bounds the output-pipe wait, so a hung `npm`/`npx` grandchild no longer
  keeps the gate (and the MCP server) alive past the timeout. Tested with a
  helper that hangs while holding a child's inherited stdout.
- Downgrade protection moved into `reconcile`, so `qakit add` and
  `qakit remove` are covered too — an older binary can no longer lower
  `qakitVersion` in `.qakit.json` via add/remove (verified: manifest stays at
  the newer version). `add`/`remove` also exit `3` on conflicts in both plain
  and `--json` modes, like `init`/`sync`.
- hooks: `.claude/settings.json` is repo-owned and never overwritten, so a
  stale PreToolUse matcher (plain `Bash` from before PowerShell/k6-MCP
  coverage) survived upgrades silently. The warning now detects it and names
  the expected matcher `Bash|PowerShell|mcp__k6__.*`.
- Release workflow waits for the `CI` check-suite of the tagged commit
  (polls up to 30 min, fails on non-success) before building and publishing —
  a tag push no longer races the main-branch CI.

## [0.4.9] — content-keyed Stop-hook skip, CI-safe env handling, token as secret

### Fixed
- hooks (Stop): the "unchanged since last green run" signature hashed only
  `git status` file names, so an edit inside an already-modified file was
  reported as "unchanged". The signature now covers HEAD, `git diff HEAD`,
  and the contents of untracked files. The state file
  `.claude/hooks/.qa-gates-state` is excluded from the signature and gitignored
  via a managed `.claude/hooks/.gitignore`.
- security-reg (api-only, web-e2e): env reads switched from `??` to `||` —
  GitHub Actions renders unset repository variables as empty strings, not
  undefined, so `JSON.parse("")` threw a SyntaxError in CI. Verified live with
  all `QAKIT_SEC_*` set to empty strings (suite skips probes, exit 0).
- ci-pipeline (api-only, web-e2e, go-api): `QAKIT_SEC_TOKEN` now comes from
  `secrets.QAKIT_SEC_TOKEN` — repository variables are not masked in Actions
  logs.

## [0.4.8] — exit codes, batch shape, read-only vibe roles, and honest doctor

### Fixed
- Exit codes: `sync --json` and both modes of `init` now exit `3` when managed
  files were skipped due to conflicts, matching the documented contract (plain
  `sync` already did).
- `sync` no longer re-warns about ordinary user edits to starter files
  (e.g. `package.json`) on every run — that warning is now scoped to `init`
  and `add`, where it is a merge hint; `sync`/`remove` stay quiet.
- MCP: a batch containing a single request now answers with a one-element
  array, as JSON-RPC 2.0 requires (previously a bare object).
- vibe adapter: read-only roles (e.g. qa-planner) no longer receive `bash` —
  Vibe has no read-only search tool, so mapping Grep/Glob to bash would let a
  "read-only" role modify files. Read-only roles keep `read_file` only;
  roles that already have Bash keep shell search.
- doctor: the Node 23.6+ minimum (native TypeScript test files) is now
  required only by the `api-only` preset; `web-e2e` and `perf-k6` require the
  Node 18 floor instead of failing on perfectly usable 18–23.5 installs.
- security-reg (Go): `QAKIT_SEC_HEADERS` is parsed as real JSON instead of
  being split on commas, so header values containing commas (cookies, dates)
  are no longer truncated.

## [0.4.7] — honest gates, hook loop prevention, and verifiable security probes

### Fixed
- `qakit verify`: presets without gates (ai-overlay) no longer claim "All gates
  green 2 times in a row" — rounds are zeroed and the CLI prints "No gates
  executed — nothing was verified". The go-api test gate runs with `-count=1`
  so round 2 is a real re-run, not a cached result. Every gate is bounded by a
  timeout (default 10m, `QAKIT_VERIFY_TIMEOUT` to override) so a hung test can
  no longer block the CLI or the MCP server; timed-out gates fail with
  `timedOut: true` in the JSON report.
- hooks (Stop): `qa-gates.sh` respects Claude Code's `stop_hook_active` (at
  most one block per response — no infinite loop when the app is broken) and
  skips gates when the working tree is unchanged since the last green run, so
  the full suite is not re-run after every response. The go-api variant also
  uses `go test -count=1`.
- hooks (PreToolUse): `block-heavy-k6.sh` now blocks heavy profiles in any
  casing or quoting (`PROFILE=LOAD`, `PROFILE="load"`, JSON `"profile":"load"`
  from k6 MCP tools), explicit `--vus` above 10 and `--duration` above 10
  minutes, and rejects `QAKIT_HEAVY_OK=1` typed into the command — only the
  user's environment can authorize heavy runs. The matcher covers Bash,
  PowerShell, and k6 MCP tools.
- hooks: a `.claude/settings.json` whose `hooks` block silently dropped the
  qakit entries now triggers a precise warning (which hook is missing) instead
  of a bare "contains the word hooks" check.
- security-reg: BOLA/BFLA probes assert exactly 403/404 (a 401 means the token
  was not applied, 5xx means a broken endpoint — neither is a pass), require an
  authenticated identity (`QAKIT_SEC_TOKEN`) and a passing control attempt
  (`QAKIT_SEC_CONTROL_URL`); Mass Assignment fails on 5xx. The ci-pipeline
  workflows now pass all `QAKIT_SEC_*` variables so probes run in CI instead of
  silently skipping.

## [0.4.6] — MCP meta params, schema validity, and CI reliability

### Fixed
- MCP: `tools/call` params now accept the spec-reserved `_meta` field (e.g.
  `progressToken` sent by Claude Code); strict validation stays on `arguments`.
- MCP: the `qakit_verify` input schema declares `"type": "object"` like every
  other tool, so schema-validating clients no longer risk rejecting
  `tools/list`.
- CI (k6-runtime): the fixture server is `fixture-server.cjs` (the perf-k6
  scaffold sets `"type": "module"`, which broke `require` in a `.js` file), and
  the kill-switch check captures `k6` output outside the subshell so it is no
  longer lost.
- CI (govulncheck): the pinned `v1.1.4` crashed on current toolchains
  (golang/go#75991); pinned to `v1.9.0`.
- ci-pipeline module: the generated workflow pins qakit to the `qakitVersion`
  recorded in `.qakit.json` (kept in sync by `qakit sync`) instead of a
  hardcoded fallback, overridable via the `QAKIT_VERSION` repository variable.
  `v0.4.6` is tagged so the referenced release actually exists.

## [0.4.5] — hooks module, verify command, and security probes

### Added
- Module `hooks`: QA gates stop depending on prompts — a Claude Code PreToolUse
  hook blocks heavy k6 profiles (`load`/`stress`/`spike`/`soak` without
  `QAKIT_HEAVY_OK=1`) and a Stop hook runs the preset's typecheck/test gates
  (`QAKIT_HOOK_GATES=0` opts out). `.claude/settings.json` stays repo-owned
  (seeded once, warned about when an existing file has no `hooks` block); hook
  scripts under `.claude/hooks/` are managed by `sync`.
- `qakit verify`: runs the preset's quality gates twice in a row ("green
  twice") and reports per-gate, per-round results as JSON (`--json`) or plain
  text; new exit code `4` (verify failed); also exposed as the `qakit_verify`
  MCP tool.
- security-reg: BOLA, BFLA, and Mass Assignment probes driven by env vars
  (`QAKIT_SEC_BOLA_URL`, `QAKIT_SEC_BFLA_URL`/`_METHOD`, `QAKIT_SEC_MA_URL`/
  `_FIELDS`), all skip-if-unset and all behind the `QAKIT_SEC_ALLOWLIST` kill
  switch; node:test, Playwright, and Go templates rewritten accordingly.

## [0.4.4] — protocol compliance, tool versions, and CI supply chain

### Fixed
- perf-k6: `TestUser` type now matches `k6/data/users.json` (`tier` field, was `role`).
- doctor: `copilot` CLI is checked alongside the other AI clients, and `node` is
  probed for version with a 23.6+ minimum (native TypeScript test files).
- MCP: JSON-RPC batching (required by the advertised 2025-03-26 revision) is now
  supported; batch and notification-only lines behave per the JSON-RPC 2.0 spec.

### Changed
- Engine: `Status`, `Diff`, and `reconcile` share one drift classification
  (`computeDrift`) so the three can never disagree; CLI commands share the file
  table and warning printers.
- Release: builds add `linux/arm64`; `checksums.txt` is signed with keyless
  Sigstore cosign (`checksums.txt.sig` + `checksums.txt.pem`).
- CI: all GitHub Actions are pinned to full commit SHAs (Dependabot updates them),
  macOS joined the test matrix, and `govulncheck` (v1.1.4) is a required gate.
- CI: new `e2e-runtime` (Playwright `--repeat-each=2 --fail-on-flaky-tests` against
  a fixture app) and `k6-runtime` (smoke gate + smoke-only kill-switch negative
  test) jobs run the generated scaffolds for real.
- Generated `ci-pipeline` workflows pin actions to commit SHAs and default the
  qakit install to `v0.4.4`.

## [0.4.3] — hardening of roles and lifecycle

### Added
- Roles for `agy`, `codex`, and `gemini` are delivered as user-invocable skills
  (`.agents/skills/<role>/SKILL.md`) so `qa-workflow-routing` references resolve
  in every adapter.
- Role tool restrictions survive translation: `tools`/`disallowedTools`
  frontmatter is parsed and translated for `vibe` (`enabled_tools`/`disabled_tools`)
  and `copilot` (`tools` allowlist with `read`/`search`/`execute`/`todo`).
- Downgrade guard: `sync`/`init` refuse to reconcile a `.qakit.json written by a
  newer qakit binary (`--force` overrides); `status` warns.
- Distinguishable exit codes: drift → 2, sync conflicts → 3, runtime error → 1.
- `init` warns when preset starter files (e.g. `package.json`) already exist with
  different content and were left untouched.

### Changed
- perf-k6: the smoke-only ban for AI agents is enforced deterministically in
  `k6/profiles.ts` (heavy profiles throw without an explicit `-e QAKIT_HEAVY_OK=1`).

## [0.4.2] — deterministic MCP and kill switches

### Fixed
- MCP: unknown tool arguments are rejected (`DisallowUnknownFields`,
  `additionalProperties: false`); a `dryRun` typo no longer writes files to disk.
  Input and output share the `dry_run` field name.
- security-reg: CI workflows no longer fall back to `BASE_URL` for
  `QAKIT_SEC_ALLOWLIST`; without an explicit allowlist suites skip non-local
  targets instead of attacking them (api-only, web-e2e, go-api).
- `init` inherits preset and adapters from an existing `.qakit.json` when they
  are not explicitly requested (CLI, TUI, MCP), so re-init never switches presets.
- `doctor` promotes preset-required tools even without an explicit `--check` list.
- web-e2e: `retries: 0` + `--fail-on-flaky-tests` in CI so flaky tests fail the
  green-twice gate.

## [0.4.1] — polish

- Hardened diff/MCP capabilities, dynamic MCP schemas, manifest-aware doctor,
  template variable substitution.

## [0.4.0] — go-api preset and Copilot adapter

- New `go-api` preset (Go Web API scaffold with security regression tests).
- New `copilot` adapter (`.github/copilot-instructions.md`, `.github/agents/*.agent.md`).

## [0.3.0] — MCP server

- `qakit mcp`: stdio MCP server (Tools, Resources, Prompts) on the same engine;
  `mcp-config` module generates starter `.mcp.json` + `qa-mcp-server` skill.

## [0.2.0] — domain presets and modules

- Presets: `web-e2e` (Playwright), `perf-k6` (Grafana k6), `api-only`.
- Modules: `ux-wcag`, `security-reg`, `ci-pipeline`; `qakit add`/`qakit remove`.

## [0.1.x] — foundation

- Single Go binary (`cobra` + `//go:embed`), commands `doctor`/`init`/`sync`/
  `status`, `.qakit.json` manifest with SHA-256 digests and local-overlay
  protection, 5 AI client adapters, interactive TUI (`huh`).
