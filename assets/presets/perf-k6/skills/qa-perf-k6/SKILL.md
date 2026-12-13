---
name: qa-perf-k6
description: Enforce Grafana k6 performance test standards — single scenario with switchable profiles, SharedArray in init, setup/teardown data budget, business checks, handleSummary baseline export, Biome linting, and hard smoke-only ban for AI agents.
---

# Performance Testing Standards (Grafana k6 — Constraints Only)

## Architecture
- **Single Scenario + Switchable Profiles:** Keep business flow logic in `k6/scenarios/*.ts` (native k6 TypeScript) and select load shape (`smoke`, `load`, `stress`, `spike`, `soak`) via `PROFILE` from `k6/profiles.ts`.
- **SharedArray in `init`:** Load JSON/CSV test data exclusively via `new SharedArray(...)` in the `init` stage so memory is shared across VUs.
- **k6 Is Not Node:** Never import Node APIs or npm packages (Faker, Clack, dotenv) from `k6/` or `config/`. Pre-generate random data with a seeded Faker script in `scripts/` into `k6/data/*.json`; k6 reads configuration only from `__ENV`, never from `.env`.
- **Data Budget (`setup` / `teardown`):** Create shared test fixtures in `setup()` and clean them up in `teardown()` — never seed or delete baseline data inside the hot VU loop.
- **Business Assertions (`check()`):** Never assert only `r.status === 200` (an empty list or HTML login redirect also returns `200`). Always verify `Content-Type` and key business payload fields inside `check()`.
- **Explicit Thresholds & Baseline (`handleSummary`):** Define objective `thresholds` (`http_req_failed`, `http_req_duration` p95/p99, `checks`), export summary metrics in `handleSummary(...)` to `k6-summary.json`, and compare against `k6-baseline.json` in CI (`npm run baseline:check`).
- **Per-Tag Thresholds & Custom Metrics:** In multi-step flows, define endpoint-scoped thresholds (e.g., `'http_req_duration{name:POST /checkout}': ['p(95)<500']`) and business `Trend`/`Rate` metrics instead of relying solely on one global aggregate; use `{ threshold: '...', abortOnFail: true }` for heavy CI profiles so runaway degradations stop early.
- **WebSocket & Browser Hygiene (`k6/ws`, `k6/browser`):** When extending beyond HTTP, always guard `k6/browser` pages with `try { ... } finally { await page.close(); }` and enforce an explicit `socket.setTimeout(() => socket.close(), ...)` in `k6/ws` so VUs never hang indefinitely.

## Non-Negotiable Bans
- **Smoke-Only for Agents:** AI agents are strictly FORBIDDEN from executing profiles heavier than `smoke` (`load`, `stress`, `spike`, `soak`). This is enforced authoritatively inside the k6 process by `k6/scenarios/checkout.ts` `setup()` + `k6/profiles.ts`: `selectProfile` refuses heavy profiles and `assertAgentLoadLimits(exec.test.options, __ENV)` reads the FINAL resolved options — `--vus 500`, `--stage 2s:500`, `K6_STAGES`, `npm run smoke -- --vus 500`, `yarn smoke --vus 500`, `$env:K6_VUS=500; npm run smoke` are all caught in-script — unless `-e QAKIT_HEAVY_OK=1` is set explicitly by a human or scheduled CI — never set `QAKIT_HEAVY_OK` yourself. The `block-heavy-k6.sh` hook is only a best-effort helper on top and must never block benign commands that merely mention k6 (`cd k6`, `git add k6`, `grep -rn k6 docs`).
- **URL Tag Cardinality Control:** Always pass `{ tags: { name: "METHOD /route/:id" } }` on dynamic URLs so unique IDs never explode Prometheus/InfluxDB time series.
- **Zero Secret Leakage:** Never print tokens, API keys, or PII via `console.log`.
- **Lint & Typecheck:** Pass `npm run lint` (Biome) and `npm run typecheck` before running the smoke gate.
