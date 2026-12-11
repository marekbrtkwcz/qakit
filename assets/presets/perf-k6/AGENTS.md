# AGENTS.md (Project Overlay — perf-k6)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Target URL:** Configured via `BASE_URL` (defaults to `http://localhost:3000`).
- **Execution Profile:** Selected via `PROFILE` (`smoke`, `load`, `stress`, `spike`, `soak`; default `smoke`).

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Unit tests (kill switch):** `npm test`
- **Smoke check (allowed for AI agents):** `npm run smoke`
- **Baseline check (optional):** `npm run baseline:check`
- **Green twice in a row:** Run `npm run smoke` twice consecutively with zero threshold breaches.

## 3. Environment & Auth Notes
- **HARD SAFETY RULE:** AI agents may ONLY run `PROFILE=smoke`. Never run `load`, `stress`, `spike`, or `soak` from an agent session or against production. Enforced in-script: EVERY scenario file must call `assertAgentLoadLimits(exec.test.options, __ENV)` at the top of its `setup()` (see `k6/scenarios/checkout.ts`). It reads the FINAL resolved options — k6 nests load in `options.scenarios` (`vus`/`startVUs`/`maxVUs`/`preAllocatedVUs`/`stages[].target`), not top-level fields — and also caps duration (≤5m) and iterations (≤1000), so `--vus 3`, `--stage 2s:3`, `K6_STAGES=2s:3` and `--vus 1 --duration 10h` are all rejected without `QAKIT_HEAVY_OK=1` in your own environment. `selectProfile` refuses heavy profiles. The `block-heavy-k6.sh` hook is only a best-effort helper on top — it cannot cover every scenario file, which is why each script must call the guard itself.
- Never log raw Authorization headers, tokens, or credentials in k6 console output.

## 4. Architecture Conventions
- Keep one business scenario per file in `k6/scenarios/` (TypeScript) and import profiles from `k6/profiles.ts`.
- Load static datasets with `SharedArray` in the `init` stage only.
- Normalize dynamic URLs with `tags: { name: "GET /items/:id" }` to prevent metric cardinality explosion.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.
- **k6 is not Node:** Files under `k6/` and `config/` cannot use Node APIs or npm packages (`@faker-js/faker`, `@clack/prompts`, `dotenv`). Those belong in `scripts/` and `tests/` only.
- **Test data:** Generate it before the run with a seeded `@faker-js/faker` script in `scripts/` that writes JSON to `k6/data/`, then load it via `SharedArray`. Records the scenario reads (such as user IDs) must exist in the system under test.
- **Configuration:** k6 reads only `__ENV`. `npm run smoke` forwards `BASE_URL` from `.env`; a direct `k6 run` needs `-e BASE_URL=...`. Never widen that allowlist with `PROFILE`, `K6_*` or `QAKIT_HEAVY_OK`.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
