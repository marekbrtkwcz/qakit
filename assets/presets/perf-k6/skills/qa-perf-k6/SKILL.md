---
name: qa-perf-k6
description: Enforce Grafana k6 performance test standards — single scenario with switchable profiles, SharedArray in init, URL tag cardinality control, and hard smoke-only ban for AI agents.
---

# Performance Testing Standards (Grafana k6 — Constraints Only)

## Architecture
- **Single Scenario + Switchable Profiles:** Keep business flow logic in `k6/scenarios/*.ts` (native k6 TypeScript) and select load shape (`smoke`, `load`, `stress`, `spike`, `soak`) via `PROFILE` from `k6/profiles.ts`.
- **SharedArray in `init`:** Load JSON/CSV test data exclusively via `new SharedArray(...)` in the `init` stage so memory is shared across VUs.
- **Explicit Thresholds:** Every scenario must define objective `thresholds` (`http_req_failed`, `http_req_duration` p95/p99).

## Non-Negotiable Bans
- **Smoke-Only for Agents:** AI agents are strictly FORBIDDEN from executing profiles heavier than `smoke` (`load`, `stress`, `spike`, `soak`). This is enforced by a deterministic kill switch in `k6/profiles.ts` (`selectProfile` refuses heavy profiles unless `-e QAKIT_HEAVY_OK=1` is set explicitly by a human or scheduled CI) — never set `QAKIT_HEAVY_OK` yourself.
- **URL Tag Cardinality Control:** Always pass `{ tags: { name: "METHOD /route/:id" } }` on dynamic URLs so unique IDs never explode Prometheus/InfluxDB time series.
- **Zero Secret Leakage:** Never print tokens, API keys, or PII via `console.log`.
