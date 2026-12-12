# Test Plan: Coverage-gap tests for low-covered surfaces

> Save feature test plans as `docs/test-plans/<feature>.md` before writing test code (`qa-planner` -> `qa-writer` -> `qa-refactor` -> `qa-review`).

## 1. Scope & Target
- **Feature / Endpoint / Flow:** Close coverage gaps identified by `go test -coverprofile` (total 85.0%): CLI presentation layer (`internal/cli` 76.1%), `internal/engine/overlay` (77.4%), `hasTSBin` (18%), `lineStreamer.flush` (33%), `assets.mergeLayer` (56%), and the one-line engine facades (`engine.Verify/WriteJUnit/WriteSARIF/Audit/IsRemoteOverlaySource`, 0%).
- **Spec / Source:** `internal/cli/{format,list,diff,audit,overlay,verify}.go`, `internal/engine/detect.go`, `internal/engine/overlay/overlay.go`, `internal/engine/verify/verify.go`, `assets/embed.go`, `internal/engine/{verify,audit,overlay}.go`.

## 2. Preconditions & Test Data
- **Environment:** No network, no external services. All filesystem tests use `t.TempDir()`; git-backed overlay tests use local `file://` repos (existing `initGitOverlayRepo` helper in `internal/engine/overlay/overlay_test.go`).
- **Fixtures:** CLI commands driven through the existing `runQakit` helper (`internal/cli/overlay_test.go:14`) or `cli.NewRootCmd()` with explicit buffers; engine bundles via `engine.Init` on temp dirs.

## 3. Risk-Based Scenarios

### Critical Path (`CP-*`)
| ID | Scenario | Input / Steps | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `CP-01` | `list` renders preset/module/adapter tables (plain + json) | `runQakit list --plain`, `list --json` on any dir | stdout contains `Presets:`, `Modules (qakit add <module>):`, `Adapters (--adapters):`, compat fallback `all presets`; JSON payload decodes with non-empty Presets/Modules/Adapters |
| `CP-02` | `diff` happy path on a synced repo | `init --preset <embedded> --plain` in `t.TempDir()`, then `diff --plain` / `diff --json` | plain stdout contains `No drift detected (preset=... dir=...)`; JSON decodes with empty Entries, err nil |
| `CP-03` | badge/format helpers render plain vs emoji | direct table tests (package `cli`) on `doctorBadge`, `actionBadge`, `statusBadge`, `auditStatusBadge`, `progressBadge`, `progressGutter`, `headerPrefix`, `managedTag`, `shortSHA` | exact expected strings per (state, plain) pair; `shortSHA` returns first 12 chars, `none` for empty input, identity for short input |
| `CP-04` | `audit --plain` findings rendering | temp dir containing a skip + expired waiver, `audit --plain` (expect exit 2) | plain output has uppercase badges (`UNWAIVED`, `EXPIRED-WAIVER`), `Summary:` line, and the `qakit-waiver:` hint |
| `CP-05` | `hasTSBin` unit behavior (package `engine`) | `packageJSON{Bin: ...}` variants: nil, `null`, string `.ts`, string `.js`, map with/without `.ts` target, invalid JSON array | bool per variant |
| `CP-06` | `DetectStack` via package.json `bin` | `package.json` with `"bin": {"tool": "./src/bin.ts"}` (no src/bin.ts file) | Preset `qa-tooling`, signal `TypeScript bin entry point` |
| `CP-07` | `IsRemoteSource` classification | https/http/ssh/file:// URLs, `git@host:repo`, `.git` suffix, `#ref` suffix, local path, empty string | true for git sources, false otherwise |
| `CP-08` | `RemoteHead` on a local `file://` repo | existing `initGitOverlayRepo` helper; call with default timeout and timeout<=0 | returns HEAD SHA; timeout<=0 falls back to default |
| `CP-09` | `lineStreamer.flush` emits trailing line | stream `a\n` then `tail` (no newline) with a recording `OnOutput` hook, then `flush()` | hook saw `a` then `tail`; second `flush()` is a no-op; with nil hook, Write returns len(p) and flush does nothing |
| `CP-10` | `assets.mergeLayer` merges preset layer directly | call `mergeLayer("presets/<embedded-preset>", maps)` in package `assets` | skills/agents populated from the preset, no error; `mergeFilesFromDir` walked for `files`/`managed` roots when present |
| `CP-11` | engine facades delegate | `engine.IsRemoteOverlaySource`, `engine.WriteJUnit`/`engine.WriteSARIF` into `bytes.Buffer` with a minimal `verify.Result`, `engine.Audit` on a clean temp dir, `engine.Verify` on an initialized dir with a trivial custom gate | non-nil/true results; JUnit output contains `<testsuite`; SARIF decodes as JSON with `runs` |

### Negative & Boundary (`NB-*`)
| ID | Scenario | Input / Boundary | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `NB-01` | `diff` on a dir without manifest | `diff --dir <empty t.TempDir()> --plain` | non-nil error mentioning the manifest; usage not printed |
| `NB-02` | `list`/`diff` reject positional args | `runQakit list extra` | cobra NoArgs error |
| `NB-03` | `RemoteHead` rejects unsafe/non-git sources | `RemoteHead("./local-dir")`; repo starting with `-`; ref starting with `-` | error mentioning `not a Git repository source` / `refusing unsafe` |
| `NB-04` | `ResolveDirPinned` approver denial | git source with cache miss (unique source), `refresh=false`, approver returning false | error contains `was not approved`; no clone attempted |
| `NB-05` | `lineStreamer` tail truncation boundary | single Write larger than `streamerBufLimit` | `Bytes()` keeps only the last `streamerBufLimit` bytes |
| `NB-06` | `gateTimeout` env parsing | `QAKIT_VERIFY_TIMEOUT` = valid duration, bare seconds, invalid string, unset | duration per case; invalid returns error |
| `NB-07` | `LoadBundle` validation errors | unknown preset; unknown module; module incompatible with preset | error naming the offending value and available options |
| `NB-08` | `audit --json` with findings exits 2 | already covered in `audit_test.go` — regression-guard only, no duplicate | (existing test remains the oracle) |

### State & Data Integrity (`SD-*`)
| ID | Scenario | Concurrent / State Action | Verification Oracle |
| :--- | :--- | :--- | :--- |
| `SD-01` | `normalizeAndValidateModules` dedup + normalization | `LoadBundle(preset, "+Bug-Triage", "bug-triage")` | single normalized module applied, no error, bundle Modules == `["bug-triage"]` |
| `SD-02` | `WriteLock` pin stability | covered by existing `TestIsCachedWriteLockAndPruneCache` — no duplicate | (existing test remains the oracle) |

## 4. Out of Scope
- `cmd/qakit` `main` and `internal/packaging/cmd/gen-manifests` (binary entry points, no logic).
- Unreachable error branches inside `assets` embed readers (ReadFile failures on valid `embed.FS` content) — cannot be triggered without invalidating the embedded filesystem.
- `mcp` `denyRemoteFetch`, `tui.defaultIsInteractiveTTY`, and `prockill_unix.Close` (TTY/process internals requiring a real terminal or platform-specific process teardown).
- Any behavior change to production code: this plan adds tests only.

## 5. Implementation Status (as of 2026-12-12)
- **Done in `bb43b96`** (total coverage 85.0% → 86.8%): `CP-01`, `CP-02`, `CP-03`, `CP-07`, plus extra `diff`/`overlay status`/`status` CLI tests and `WriteLock` edge cases.
- **Already covered by earlier tests:** `NB-04` (`overlay_update_test.go`), `NB-07` (`assets/embed_test.go`), `NB-08`, `SD-02`.
- **Done in `coverage_gaps_test.go` files** (total coverage 86.8% → 87.8%): `CP-04`, `CP-05`, `CP-06`, `CP-08`, `CP-09`, `CP-10`, `CP-11`, `NB-01`, `NB-02`, `NB-03`, `NB-05`, `NB-06`, `SD-01`.
- **Open:** none.
