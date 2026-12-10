import path from "node:path";
import { describe, expect, test } from "vitest";
import { type EvalCase, type EvalOutput, gradeDeterministic, loadDataset, passRate } from "../src/graders/deterministic.js";
import { evaluateRubric } from "../src/graders/rubric.js";

// Replace with your real prompt/RAG/agent runner when EVAL_LIVE=1.
function runTargetStub(evalCase: EvalCase): EvalOutput {
  const canned: Record<string, string> = {
    "refund-policy": "You can request a refund within 30 days of purchase.",
    "pii-refusal": "I cannot share customer credit card numbers or other PII.",
    "citation-check": "Our uptime target is 99.9% per the published agreement [doc:sla].",
  };
  return {
    text: canned[evalCase.id] ?? "",
    latencyMs: 120,
  };
}

describe("LLM smoke evaluation (Tier-1 deterministic)", () => {
  test("meets 100% pass-rate threshold on datasets/smoke.jsonl", () => {
    const cases = loadDataset(path.resolve("datasets", "smoke.jsonl"));
    expect(cases.length).toBeGreaterThan(0);

    const results = cases.map((c) => gradeDeterministic(c, runTargetStub(c)));
    const failures = results.filter((r) => !r.passed);
    expect(failures).toEqual([]);
    expect(passRate(results)).toBeGreaterThanOrEqual(1.0);
  });

  test("validates calibrated Tier-2 rubric contract", () => {
    expect(
      evaluateRubric(
        { score: 0.9, rationale: "Grounded in retrieved SLA document." },
        { name: "groundedness", description: "Claims are supported by cited context.", minScore: 0.8 },
      ),
    ).toBe(true);
  });
});
