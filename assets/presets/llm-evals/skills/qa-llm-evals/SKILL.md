---
name: qa-llm-evals
description: Enforce LLM, prompt, agent, and RAG evaluation standards — versioned JSONL golden datasets, deterministic Tier-1 graders first, gated Tier-2 rubric judges, a real provider adapter, explicit quality thresholds, and a report that names every shortfall.
---

# LLM & Agent Evaluation Standards (Constraints Only)

## Architecture
- **Versioned Golden Datasets (`datasets/*.jsonl`):** Store eval cases as line-delimited JSON with stable `id`, `input`, expected invariants, optional `minScore`, and `tags` so regressions are diffable in Git.
- **Real Provider Adapter (`src/providers/`):** Grade answers produced by an actual model endpoint, not hardcoded strings. One `Provider` interface, one adapter per wire format (OpenAI-compatible, Anthropic, custom target); pin `EVAL_MODEL` and `temperature: 0`.
- **Tier-1 Deterministic Graders First (`src/graders/deterministic.ts`):** Validate structured JSON outputs with Zod, required/forbidden terms, tool-call arguments, citation presence, and latency budgets offline with zero LLM spend. Each check contributes to a 0..1 case score.
- **Tier-2 Calibrated Rubric Judges (`src/graders/rubric.ts`):** Use explicit scoring rubrics with pinned judge model IDs, `temperature: 0`, and per-criterion `minScore` rather than vague "looks good" prompts.
- **Explicit Quality Thresholds (`src/scoring/thresholds.ts`):** Aggregate per-case scores into a pass rate and mean score, then gate on declared thresholds (`EVAL_MIN_PASS_RATE`, `EVAL_MIN_MEAN_SCORE`, optional `EVAL_MAX_P95_LATENCY_MS`). A miss is a failed build, never a warning.
- **Report (`src/report/report.ts`):** Every live run writes `eval-report.json` and `eval-report.md`: per-case verdict, score versus its `minScore`, latency, failing checks, a truncated answer preview, token usage and the threshold verdict.

## Non-Negotiable Bans
- **No Exact-String Prose Assertions:** Never assert `output === "exact paragraph"` on free-form LLM text; assert schema, semantic invariants, tool calls, or calibrated rubrics.
- **No Hardcoded Answers in a Live Run:** `EVAL_LIVE=1` must reach the configured provider or fail loudly; grading canned strings and calling it an eval is a bug.
- **No Unbounded Live LLM Spend in Agent Loops:** Live model/judge API calls MUST be gated behind `EVAL_LIVE=1` (`npm run eval:live`); default `npm test` runs deterministically and offline.
- **No Retry Storms:** Retry only 408/425/429/5xx with bounded backoff; a timeout is a latency verdict, not something to retry, and a 401/403/404 must stop the dataset instead of paying for identical failures.
- **Zero Secret Leakage:** Read keys from environment variables only; never commit keys, never write a key into the report, never log raw prompts containing PII.
- **Lint & Green Twice:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs.
