# AGENTS.md (Project Overlay — llm-evals)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Golden Datasets (`datasets/*.jsonl`):** Versioned prompt/RAG/agent evaluation cases.
- **Deterministic Graders (`src/graders/deterministic.ts`):** Tier-1 offline checks (Zod schema, required/forbidden invariants, latency budget).
- **Rubric Graders (`src/graders/rubric.ts`):** Tier-2 calibrated scoring contracts gated behind `EVAL_LIVE=1`.

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Deterministic smoke evals (single run):** `npm test`
- **Deterministic smoke evals (green twice in a row):** `npm test && npm test`
- **Live judge evals (human/CI opt-in):** `EVAL_LIVE=1 npm test`

## 3. Environment & Auth Notes
- Keep model API keys in `.env` (gitignored) or CI secrets. Default test runs must succeed offline without any API key.

## 4. Architecture Conventions
- Always add a Tier-1 deterministic check before introducing a Tier-2 LLM judge.
- Pin model IDs and `temperature: 0` in live eval configs; enforce explicit pass-rate thresholds per dataset.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
