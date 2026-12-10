import { type EnvSource, numberEnv } from "../env.js";

/** Suite-level quality bar. A run that misses any of these fails, loudly. */
export interface Thresholds {
  /** Minimum share of passing cases (0..1). */
  minPassRate: number;
  /** Minimum mean case score (0..1). */
  minMeanScore: number;
  /** p95 latency budget in ms; 0 disables the latency check. */
  maxP95LatencyMs: number;
}

export const DEFAULT_THRESHOLDS: Thresholds = {
  minPassRate: 0.9,
  minMeanScore: 0.8,
  maxP95LatencyMs: 0,
};

/** Reads the thresholds from EVAL_MIN_PASS_RATE / EVAL_MIN_MEAN_SCORE / EVAL_MAX_P95_LATENCY_MS. */
export function thresholdsFromEnv(env: EnvSource = process.env): Thresholds {
  return {
    minPassRate: numberEnv(env, "EVAL_MIN_PASS_RATE", { fallback: DEFAULT_THRESHOLDS.minPassRate, min: 0, max: 1 }),
    minMeanScore: numberEnv(env, "EVAL_MIN_MEAN_SCORE", { fallback: DEFAULT_THRESHOLDS.minMeanScore, min: 0, max: 1 }),
    maxP95LatencyMs: numberEnv(env, "EVAL_MAX_P95_LATENCY_MS", {
      fallback: DEFAULT_THRESHOLDS.maxP95LatencyMs,
      min: 0,
    }),
  };
}

/** The per-case numbers the summary aggregates. */
export interface ScoredCase {
  passed: boolean;
  score: number;
  latencyMs: number;
}

export interface EvalSummary {
  cases: number;
  passed: number;
  failed: number;
  passRate: number;
  meanScore: number;
  p95LatencyMs: number;
  inputTokens: number;
  outputTokens: number;
}

export function summarise(
  cases: ScoredCase[],
  tokens: { inputTokens?: number; outputTokens?: number } = {},
): EvalSummary {
  const passed = cases.filter((entry) => entry.passed).length;
  const scoreSum = cases.reduce((total, entry) => total + entry.score, 0);

  return {
    cases: cases.length,
    passed,
    failed: cases.length - passed,
    passRate: cases.length === 0 ? 0 : round(passed / cases.length),
    meanScore: cases.length === 0 ? 0 : round(scoreSum / cases.length),
    p95LatencyMs: percentile(
      cases.map((entry) => entry.latencyMs),
      95,
    ),
    inputTokens: tokens.inputTokens ?? 0,
    outputTokens: tokens.outputTokens ?? 0,
  };
}

/** Nearest-rank percentile; an empty sample reports 0 instead of NaN. */
export function percentile(values: number[], p: number): number {
  if (values.length === 0) {
    return 0;
  }
  const sorted = [...values].sort((a, b) => a - b);
  const rank = Math.ceil((clamp(p, 0, 100) / 100) * sorted.length);
  return sorted[clamp(rank, 1, sorted.length) - 1] ?? 0;
}

export interface ThresholdVerdict {
  passed: boolean;
  failures: string[];
}

/**
 * Compares an aggregate summary against the thresholds. Every failure is
 * reported with both numbers, so a red CI log says how far off the run is
 * instead of just "eval failed".
 */
export function evaluateThresholds(summary: EvalSummary, thresholds: Thresholds): ThresholdVerdict {
  const failures: string[] = [];

  if (summary.cases === 0) {
    failures.push("the dataset is empty: nothing was evaluated");
  }
  if (summary.passRate < thresholds.minPassRate) {
    failures.push(`pass rate ${percent(summary.passRate)} is below the ${percent(thresholds.minPassRate)} threshold`);
  }
  if (summary.meanScore < thresholds.minMeanScore) {
    failures.push(`mean score ${summary.meanScore.toFixed(3)} is below the ${thresholds.minMeanScore.toFixed(3)} threshold`);
  }
  if (thresholds.maxP95LatencyMs > 0 && summary.p95LatencyMs > thresholds.maxP95LatencyMs) {
    failures.push(`p95 latency ${Math.round(summary.p95LatencyMs)}ms exceeds the ${thresholds.maxP95LatencyMs}ms budget`);
  }

  return { passed: failures.length === 0, failures };
}

function percent(value: number): string {
  return `${(value * 100).toFixed(1)}%`;
}

function round(value: number): number {
  return Math.round(value * 1000) / 1000;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}
