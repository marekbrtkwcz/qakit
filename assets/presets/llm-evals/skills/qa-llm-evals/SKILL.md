---
name: qa-llm-evals
description: Enforce LLM, prompt, agent, and RAG evaluation standards — versioned JSONL golden datasets, deterministic Tier-1 graders first, gated Tier-2 rubric judges, pass-rate regression thresholds, and zero secret leakage.
---

# LLM & Agent Evaluation Standards (Constraints Only)

## Architecture
- **Versioned Golden Datasets (`datasets/*.jsonl`):** Store eval cases as line-delimited JSON with stable `id`, `input`, `expected` invariants, and `tags` so regressions are diffable in Git.
- **Tier-1 Deterministic Graders First (`src/graders/deterministic.ts`):** Validate structured JSON outputs with Zod, required/forbidden terms, tool-call arguments, citation presence, and latency/token budgets offline with zero LLM spend.
- **Tier-2 Calibrated Rubric Judges (`src/graders/rubric.ts`):** Use explicit scoring rubrics with pinned judge model IDs, `temperature: 0`, and pass-rate thresholds rather than vague "looks good" prompts.
- **Explicit Regression Gate:** Aggregate per-case scores into a dataset pass rate and fail CI when the pass rate drops below the declared threshold.

## Non-Negotiable Bans
- **No Exact-String Prose Assertions:** Never assert `output === "exact paragraph"` on free-form LLM text; assert schema, semantic invariants, tool calls, or calibrated rubrics.
- **No Unbounded Live LLM Spend in Agent Loops:** Live model/judge API calls MUST be gated behind `EVAL_LIVE=1`; default `npm test` / `npm run eval:smoke` runs deterministically without paid API calls.
- **Zero Secret Leakage:** Read `GEMINI_API_KEY`, `OPENAI_API_KEY`, or `ANTHROPIC_API_KEY` from environment variables only; never commit keys or log raw prompts containing PII.
- **Lint & Green Twice:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs.
