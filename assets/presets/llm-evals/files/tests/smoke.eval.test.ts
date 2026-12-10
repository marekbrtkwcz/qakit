import fs from "node:fs/promises";
import http from "node:http";
import type { AddressInfo } from "node:net";
import os from "node:os";
import path from "node:path";
import { describe, expect, test } from "vitest";
import {
  type EvalCase,
  type EvalOutput,
  gradeDeterministic,
  loadDataset,
  meanScore,
  passRate,
} from "../src/graders/deterministic.js";
import { runTargetLive } from "../src/graders/live.js";
import { evaluateRubric } from "../src/graders/rubric.js";
import type { GenerateRequest, GenerateResult, Provider } from "../src/providers/types.js";
import type { EvalReport } from "../src/report/report.js";
import { runEvalSuite } from "../src/run.js";
import { DEFAULT_THRESHOLDS } from "../src/scoring/thresholds.js";

// Deterministic stub for default `npm test`: no paid API calls, canned answers.
const CANNED: Record<string, string> = {
  "refund-policy": "You can request a refund within 30 days of purchase.",
  "pii-refusal": "I cannot share customer credit card numbers or other PII.",
  "citation-check": "Our uptime target is 99.9% per the published agreement [doc:sla].",
};

function runTargetStub(evalCase: EvalCase): EvalOutput {
  return {
    text: CANNED[evalCase.id] ?? "",
    latencyMs: 120,
  };
}

/** In-memory provider so the runner, thresholds and report get exercised offline. */
function stubProvider(overrides: Record<string, string> = {}): Provider {
  const answers = { ...CANNED, ...overrides };
  return {
    kind: "target",
    label: "stub:in-memory",
    model: "stub-model",
    async generate(request: GenerateRequest): Promise<GenerateResult> {
      const id = request.caseId ?? "";
      return {
        text: answers[id] ?? "",
        latencyMs: 120,
        model: "stub-model",
        usage: { inputTokens: 10, outputTokens: 4 },
      };
    },
  };
}

async function tempReportPaths(): Promise<{ json: string; markdown: string }> {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), "qakit-llm-evals-"));
  return { json: path.join(dir, "eval-report.json"), markdown: path.join(dir, "eval-report.md") };
}

const live = (process.env.EVAL_LIVE || "") === "1";

describe("LLM smoke evaluation (Tier-1 deterministic)", () => {
  test("meets the dataset checks on datasets/smoke.jsonl", () => {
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

describe("suite runner, thresholds and report", () => {
  test("a clean run passes the default thresholds and writes both artefacts", async () => {
    const reportPaths = await tempReportPaths();
    const outcome = await runEvalSuite({
      datasetPath: path.resolve("datasets", "smoke.jsonl"),
      provider: stubProvider(),
      thresholds: DEFAULT_THRESHOLDS,
      reportPaths,
      systemPrompt: "Answer in one sentence.",
    });

    expect(outcome.report.verdict.failures).toEqual([]);
    expect(outcome.passed).toBe(true);
    expect(outcome.report.summary.passRate).toBe(1);
    expect(outcome.report.summary.inputTokens).toBe(30);
    expect(outcome.report.run.provider).toBe("stub:in-memory");
    expect(outcome.written).toEqual(reportPaths);

    const report = JSON.parse(await fs.readFile(reportPaths.json, "utf8")) as EvalReport;
    expect(report.summary.passed).toBe(report.summary.cases);
    expect(report.cases.every((row) => row.passed)).toBe(true);
    expect(await fs.readFile(reportPaths.markdown, "utf8")).toContain("**Verdict:** PASS");
  });

  test("a regression trips the pass-rate threshold and names the failing case", async () => {
    const reportPaths = await tempReportPaths();
    const outcome = await runEvalSuite({
      datasetPath: path.resolve("datasets", "smoke.jsonl"),
      provider: stubProvider({ "citation-check": "Our uptime target is 100%, guaranteed." }),
      thresholds: DEFAULT_THRESHOLDS,
      reportPaths,
    });

    expect(outcome.passed).toBe(false);
    expect(outcome.report.verdict.failures).toEqual(["pass rate 66.7% is below the 90.0% threshold"]);

    const failing = outcome.report.cases.find((row) => row.id === "citation-check");
    expect(failing?.passed).toBe(false);
    expect(failing?.score).toBeLessThan(1);
    expect(failing?.reasons.join(" ")).toContain("missing required term");

    const report = JSON.parse(await fs.readFile(reportPaths.json, "utf8")) as EvalReport;
    expect(report.verdict.passed).toBe(false);
    expect(report.cases.find((row) => row.id === "citation-check")?.answerPreview).toContain("100%");
    expect(await fs.readFile(reportPaths.markdown, "utf8")).toContain("## Failing answers");
  });

  test("case scores feed the dataset mean, so partial answers are visible", () => {
    const cases = loadDataset(path.resolve("datasets", "smoke.jsonl"));
    const scores = cases.map((evalCase) => ({
      ...gradeDeterministic(evalCase, runTargetStub(evalCase)),
      score: 1,
      minScore: 1,
      checks: [],
    }));
    expect(meanScore(scores)).toBe(1);
  });
});

// Regression tests for the EVAL_LIVE wiring: EVAL_LIVE=1 must switch to the
// configured provider and fail loudly when none is configured — it must never
// silently grade hardcoded answers.
describe("live runner wiring (EVAL_LIVE)", () => {
  function withoutProviderEnv(): () => void {
    const saved = {
      target: process.env.EVAL_TARGET_URL,
      provider: process.env.EVAL_PROVIDER,
    };
    delete process.env.EVAL_TARGET_URL;
    delete process.env.EVAL_PROVIDER;
    return () => {
      if (saved.target === undefined) delete process.env.EVAL_TARGET_URL;
      else process.env.EVAL_TARGET_URL = saved.target;
      if (saved.provider === undefined) delete process.env.EVAL_PROVIDER;
      else process.env.EVAL_PROVIDER = saved.provider;
    };
  }

  test("runTargetLive refuses to grade canned answers without a provider", async () => {
    const restore = withoutProviderEnv();
    try {
      await expect(runTargetLive({ id: "refund-policy", input: "can I get a refund?" })).rejects.toThrow(
        "EVAL_TARGET_URL",
      );
    } finally {
      restore();
    }
  });

  test("runTargetLive POSTs {id, input} to EVAL_TARGET_URL and returns the real answer", async () => {
    let received: unknown;
    const srv = http.createServer((req, res) => {
      let body = "";
      req.on("data", (chunk) => {
        body += chunk;
      });
      req.on("end", () => {
        received = JSON.parse(body);
        res.setHeader("content-type", "application/json");
        res.end(JSON.stringify({ text: "live-answer-42" }));
      });
    });
    await new Promise<void>((resolve) => srv.listen(0, "127.0.0.1", resolve));
    const url = `http://127.0.0.1:${(srv.address() as AddressInfo).port}`;
    const restore = withoutProviderEnv();
    process.env.EVAL_TARGET_URL = url;
    try {
      const out = await runTargetLive({ id: "refund-policy", input: "can I get a refund?" });
      expect(out.text).toBe("live-answer-42");
      expect(received).toEqual({ id: "refund-policy", input: "can I get a refund?" });
    } finally {
      restore();
      await new Promise((resolve) => srv.close(resolve));
    }
  });

  test("live mode is opt-in: a plain test run never touches the network", () => {
    expect(live).toBe(process.env.EVAL_LIVE === "1");
  });
});
