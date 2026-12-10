import { describe, expect, test } from "vitest";
import {
  type EvalSummary,
  evaluateThresholds,
  percentile,
  summarise,
  DEFAULT_THRESHOLDS,
} from "../src/scoring/thresholds.js";

function summary(overrides: Partial<EvalSummary> = {}): EvalSummary {
  return {
    cases: 4,
    passed: 4,
    failed: 0,
    passRate: 1,
    meanScore: 1,
    p95LatencyMs: 500,
    inputTokens: 0,
    outputTokens: 0,
    ...overrides,
  };
}

describe("aggregation", () => {
  test("computes pass rate, mean score, p95 latency and token totals", () => {
    const result = summarise(
      [
        { passed: true, score: 1, latencyMs: 100 },
        { passed: false, score: 0.5, latencyMs: 200 },
        { passed: true, score: 0.75, latencyMs: 300 },
      ],
      { inputTokens: 30, outputTokens: 12 },
    );

    expect(result.cases).toBe(3);
    expect(result.passed).toBe(2);
    expect(result.failed).toBe(1);
    expect(result.passRate).toBe(0.667);
    expect(result.meanScore).toBe(0.75);
    expect(result.p95LatencyMs).toBe(300);
    expect(result.inputTokens).toBe(30);
    expect(result.outputTokens).toBe(12);
  });

  test("an empty dataset aggregates to zeros instead of NaN", () => {
    const result = summarise([]);
    expect(result).toMatchObject({ cases: 0, passRate: 0, meanScore: 0, p95LatencyMs: 0 });
    expect(Number.isNaN(result.p95LatencyMs)).toBe(false);
  });

  test("percentile uses nearest rank and clamps its inputs", () => {
    expect(percentile([], 95)).toBe(0);
    expect(percentile([42], 95)).toBe(42);
    expect(percentile([10, 20, 30, 40], 50)).toBe(20);
    expect(percentile([10, 20, 30, 40], 100)).toBe(40);
    expect(percentile([10, 20, 30, 40], 0)).toBe(10);
    const wide = Array.from({ length: 100 }, (_value, index) => index + 1);
    expect(percentile(wide, 95)).toBe(95);
  });
});

describe("threshold gate", () => {
  test("passes when every threshold is met", () => {
    const verdict = evaluateThresholds(summary(), { ...DEFAULT_THRESHOLDS, maxP95LatencyMs: 800 });
    expect(verdict.passed).toBe(true);
    expect(verdict.failures).toEqual([]);
  });

  test("reports the pass-rate shortfall with both numbers", () => {
    const verdict = evaluateThresholds(summary({ cases: 3, passed: 2, passRate: 0.667 }), DEFAULT_THRESHOLDS);
    expect(verdict.passed).toBe(false);
    expect(verdict.failures[0]).toBe("pass rate 66.7% is below the 90.0% threshold");
  });

  test("reports the mean-score shortfall", () => {
    const verdict = evaluateThresholds(summary({ meanScore: 0.5 }), { ...DEFAULT_THRESHOLDS, minMeanScore: 0.9 });
    expect(verdict.passed).toBe(false);
    expect(verdict.failures).toEqual(["mean score 0.500 is below the 0.900 threshold"]);
  });

  test("a latency budget of zero disables the latency check", () => {
    const slow = summary({ p95LatencyMs: 60_000 });
    expect(evaluateThresholds(slow, { ...DEFAULT_THRESHOLDS, maxP95LatencyMs: 0 }).passed).toBe(true);
    expect(evaluateThresholds(slow, { ...DEFAULT_THRESHOLDS, maxP95LatencyMs: 1000 }).failures).toEqual([
      "p95 latency 60000ms exceeds the 1000ms budget",
    ]);
  });

  test("every failure is reported at once, an empty dataset included", () => {
    const verdict = evaluateThresholds(
      summary({ cases: 0, passed: 0, passRate: 0, meanScore: 0, p95LatencyMs: 0 }),
      { minPassRate: 0.5, minMeanScore: 0.5, maxP95LatencyMs: 100 },
    );
    expect(verdict.passed).toBe(false);
    expect(verdict.failures).toHaveLength(3);
    expect(verdict.failures[0]).toContain("dataset is empty");
  });
});
