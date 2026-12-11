# AGENTS.md (Project Overlay — perf-k6)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Target URL:** Configured via `BASE_URL` (defaults to `http://localhost:3000`).
- **Execution Profile:** Selected via `PROFILE` (`smoke`, `load`, `stress`, `spike`, `soak`; default `smoke`).

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Smoke check (allowed for AI agents):** `k6 run -e PROFILE=smoke k6/scenarios/checkout.ts`
- **Baseline check (optional):** `npm run baseline:check`
- **Green twice in a row:** Run `k6 run -e PROFILE=smoke k6/scenarios/checkout.ts` twice consecutively with zero threshold breaches.

## 3. Environment & Auth Notes
- **HARD SAFETY RULE:** AI agents may ONLY run `PROFILE=smoke`. Never run `load`, `stress`, `spike`, or `soak` from an agent session or against production. Enforced in-script: `checkout.ts` `setup()` calls `assertAgentLoadLimits(exec.test.options, __ENV)`, which reads the FINAL resolved options (so `--vus 3`, `--stage 2s:3`, `K6_STAGES=...` are all caught, not just `K6_VUS`) and caps the peak at 1 VU; `selectProfile` refuses heavy profiles — all without `QAKIT_HEAVY_OK=1` in your own environment. The `block-heavy-k6.sh` hook is only a best-effort helper.
- Never log raw Authorization headers, tokens, or credentials in k6 console output.

## 4. Architecture Conventions
- Keep one business scenario per file in `k6/scenarios/` (TypeScript) and import profiles from `k6/profiles.ts`.
- Load static datasets with `SharedArray` in the `init` stage only.
- Normalize dynamic URLs with `tags: { name: "GET /items/:id" }` to prevent metric cardinality explosion.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
