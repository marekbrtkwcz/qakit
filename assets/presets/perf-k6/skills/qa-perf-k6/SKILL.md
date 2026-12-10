---
name: qa-perf-k6
description: Enforce Grafana k6 performance test standards — single scenario with switchable profiles, SharedArray in init, setup/teardown data budget, business checks, handleSummary baseline export, Biome linting, and hard smoke-only ban for AI agents.
---

# Performance Testing Standards (Grafana k6 — Constraints Only)

## Architecture
- **Single Scenario + Switchable Profiles:** Keep business flow logic in `k6/scenarios/*.ts` (native k6 TypeScript) and select load shape (`smoke`, `load`, `stress`, `spike`, `soak`) via `PROFILE` from `k6/profiles.ts`.
- **SharedArray in `init`:** Load JSON/CSV test data exclusively via `new SharedArray(...)` in the `init` stage so memory is shared across VUs.
- **Data Budget (`setup` / `teardown`):** Create shared test fixtures in `setup()` and clean them up in `teardown()` — never seed or delete baseline data inside the hot VU loop.
- **Business Assertions (`check()`):** Never assert only `r.status === 200` (an empty list or HTML login redirect also returns `200`). Always verify `Content-Type` and key business payload fields inside `check()`.
- **Explicit Thresholds & Baseline (`handleSummary`):** Define objective `thresholds` (`http_req_failed`, `http_req_duration` p95/p99, `checks`), export summary metrics in `handleSummary(...)` to `k6-summary.json`, and compare against `k6-baseline.json` in CI (`npm run baseline:check`).

## Non-Negotiable Bans
- **Smoke-Only for Agents:** AI agents are strictly FORBIDDEN from executing profiles heavier than `smoke` (`load`, `stress`, `spike`, `soak`). This is enforced by a deterministic kill switch in `k6/profiles.ts` (`selectProfile` refuses heavy profiles unless `-e QAKIT_HEAVY_OK=1` is set explicitly by a human or scheduled CI) — never set `QAKIT_HEAVY_OK` yourself.
- **URL Tag Cardinality Control:** Always pass `{ tags: { name: "METHOD /route/:id" } }` on dynamic URLs so unique IDs never explode Prometheus/InfluxDB time series.
- **Zero Secret Leakage:** Never print tokens, API keys, or PII via `console.log`.
- **Lint & Typecheck:** Pass `npm run lint` (Biome) and `npm run typecheck` before running the smoke gate.
