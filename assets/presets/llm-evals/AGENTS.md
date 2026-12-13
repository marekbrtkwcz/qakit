# AGENTS.md (Project Overlay — llm-evals)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Golden Datasets (`datasets/*.jsonl`):** Versioned prompt/RAG/agent evaluation cases. Every case carries a stable `id`, `input`, `requiredTerms`/`forbiddenTerms`, `maxLatencyMs`, optional `minScore` (0..1, default 1 = every check must pass) and `tags`.
- **Provider adapters (`src/providers/`):** One wire format per vendor behind a single `Provider` interface — `openai.ts` (OpenAI, Mistral, Azure, Ollama, vLLM: any OpenAI-compatible `/chat/completions`), `anthropic.ts` (messages API with typed content blocks), `target.ts` (your own endpoint speaking the legacy `POST {id, input} -> {text}` contract).
- **Deterministic Graders (`src/graders/deterministic.ts`):** Tier-1 offline checks (Zod schema, required/forbidden invariants, latency budget) turned into a 0..1 case score.
- **Rubric Graders (`src/graders/rubric.ts`):** Tier-2 calibrated scoring contracts for a judge model.
- **Quality thresholds (`src/scoring/thresholds.ts`):** the suite gate — minimum pass rate, minimum mean score, optional p95 latency budget.
- **Report (`src/report/report.ts`):** `eval-report.json` (machine-readable) and `eval-report.md` (human summary) with per-case scores, reasons, latency, token usage and the threshold verdict.

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Deterministic smoke evals (single run):** `npm test`
- **Deterministic smoke evals (green twice in a row):** `npm test && npm test`
- **Live provider evals (opt-in, real spend):** `npm run eval:live`

## 3. Environment & Auth Notes
- `npm test` must stay offline and key-free: it grades in-memory stub answers.
- `EVAL_PROVIDER` selects the adapter: `openai`, `anthropic` or `target` (defaults to `target` when only `EVAL_TARGET_URL` is set).
- `EVAL_MODEL` is required for `openai`/`anthropic` (pin the model id). `EVAL_API_KEY`, or the vendor variable (`OPENAI_API_KEY`, `MISTRAL_API_KEY`, `ANTHROPIC_API_KEY`).
- `EVAL_API_BASE_URL` overrides the endpoint (`https://api.openai.com/v1`, `https://api.anthropic.com/v1`), which is how you point at Ollama, vLLM, Azure or a gateway.
- `EVAL_TIMEOUT_MS` (default 30000), `EVAL_MAX_RETRIES` (default 2, only 429/5xx/408/425 are retried), `EVAL_TEMPERATURE` (unset by default — Anthropic 400s on an explicit temperature; sent only when set), `EVAL_MAX_TOKENS` (default 4096, counts thinking tokens on Anthropic), `EVAL_SYSTEM_PROMPT`.
- Thresholds: `EVAL_MIN_PASS_RATE` (default 0.9), `EVAL_MIN_MEAN_SCORE` (default 0.8), `EVAL_MAX_P95_LATENCY_MS` (default 0 = disabled).
- Report: `EVAL_REPORT_PATH` (default `eval-report.json`), `EVAL_REPORT_MARKDOWN_PATH` (default `eval-report.md`). Both are gitignored.
- Keep keys in `.env` (gitignored) or CI secrets. Only `npm run eval:live` loads `.env`; real environment variables win over it. The report never contains a credential.

## 4. Architecture Conventions
- Always add a Tier-1 deterministic check before introducing a Tier-2 LLM judge.
- Pin model IDs and `temperature: 0` in live eval configs; enforce explicit thresholds per dataset instead of "looks good".
- A configuration error (unknown provider, missing key/model, bad number) must fail before the first paid request.
- Cases run sequentially so a latency budget means something; never measure latency under self-inflicted concurrency.
- Treat a threshold miss as a build failure: the run exits non-zero and the report names the shortfall with both numbers.
- **CLI & menus:** Build project menus and helper CLIs with `@clack/prompts` in `scripts/`. Every prompt needs a flag equivalent; without a TTY (CI, AI agents) never wait for input.
- **Random data:** Generate it only with `@faker-js/faker` (no `Math.random()` helpers). Set the seed explicitly and print it on failure so a red run can be reproduced.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
