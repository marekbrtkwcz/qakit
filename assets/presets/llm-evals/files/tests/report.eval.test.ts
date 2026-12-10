import fs from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { describe, expect, test } from "vitest";
import type { CheckResult } from "../src/graders/deterministic.js";
import {
  buildReport,
  type EvalReport,
  previewAnswer,
  toConsoleLines,
  toMarkdown,
  writeReport,
} from "../src/report/report.js";
import { DEFAULT_THRESHOLDS, summarise } from "../src/scoring/thresholds.js";

const passCheck: CheckResult = { name: "answer", passed: true, detail: "answer is not empty" };
const failCheck: CheckResult = { name: "requires:[doc:sla]", passed: false, detail: 'missing required term "[doc:sla]"' };

function fixtureReport(): EvalReport {
  const summary = summarise([
    { passed: true, score: 1, latencyMs: 120 },
    { passed: false, score: 0.5, latencyMs: 900 },
  ]);
  return buildReport({
    run: {
      startedAt: "2026-01-02T03:04:05.000Z",
      durationMs: 1234,
      provider: "openai-compatible:gpt-4o-mini @ https://api.openai.com/v1",
      model: "gpt-4o-mini",
      dataset: "datasets/smoke.jsonl",
    },
    summary,
    thresholds: { ...DEFAULT_THRESHOLDS, maxP95LatencyMs: 500 },
    verdict: { passed: false, failures: ["pass rate 50.0% is below the 90.0% threshold"] },
    cases: [
      {
        id: "refund-policy",
        passed: true,
        score: 1,
        minScore: 1,
        latencyMs: 120,
        checks: [passCheck],
        reasons: [],
        answerPreview: "You can request a refund within 30 days.",
        answerTruncated: false,
      },
      {
        id: "citation-check",
        passed: false,
        score: 0.5,
        minScore: 1,
        latencyMs: 900,
        checks: [failCheck],
        reasons: [failCheck.detail],
        answerPreview: "Our uptime target is | 99.9% |",
        answerTruncated: true,
      },
    ],
  });
}

describe("report content", () => {
  test("markdown states the verdict, the thresholds and every case", () => {
    const markdown = toMarkdown(fixtureReport());

    expect(markdown).toContain("# LLM evaluation report");
    expect(markdown).toContain("**Verdict:** FAIL");
    expect(markdown).toContain("openai-compatible:gpt-4o-mini");
    expect(markdown).toContain("Threshold failures");
    expect(markdown).toContain("pass rate 50.0% is below the 90.0% threshold");
    expect(markdown).toContain("| `refund-policy` | pass |");
    expect(markdown).toContain("| `citation-check` | FAIL |");
    expect(markdown).toContain("p95 latency ≤ 500ms");
    expect(markdown).toContain("## Failing answers");
    expect(markdown).toContain("Our uptime target is | 99.9% |");
  });

  test("table cells escape pipes so a reason cannot split the row", () => {
    const report = fixtureReport();
    const failingCase = report.cases[1];
    if (failingCase === undefined) {
      throw new Error("fixture is missing the failing case");
    }
    failingCase.reasons = ['contains forbidden term "a|b"'];

    expect(toMarkdown(report)).toContain('contains forbidden term "a\\|b"');
  });

  test("console lines stay one-per-case and end with a verdict", () => {
    const lines = toConsoleLines(fixtureReport());

    expect(lines[0]).toContain("PASS refund-policy");
    expect(lines[1]).toContain("FAIL citation-check");
    expect(lines[1]).toContain('missing required term "[doc:sla]"');
    expect(lines[2]).toContain("summary cases=2 passed=1 failed=1");
    expect(lines[3]).toBe("verdict: FAIL — pass rate 50.0% is below the 90.0% threshold");
  });

  test("a passing run says so instead of listing failures", () => {
    const report = fixtureReport();
    const passing = { ...report, verdict: { passed: true, failures: [] }, thresholds: DEFAULT_THRESHOLDS };
    expect(toConsoleLines(passing).at(-1)).toBe("verdict: PASS (thresholds met)");
    expect(toMarkdown(passing)).not.toContain("Threshold failures");
  });
});

describe("report artefacts", () => {
  test("writes JSON and Markdown, creating the directory", async () => {
    const dir = await fs.mkdtemp(path.join(os.tmpdir(), "qakit-eval-report-"));
    const paths = { json: path.join(dir, "nested", "eval-report.json"), markdown: path.join(dir, "nested", "eval-report.md") };

    const written = await writeReport(fixtureReport(), paths);
    expect(written).toEqual(paths);

    const parsed = JSON.parse(await fs.readFile(paths.json, "utf8")) as EvalReport;
    expect(parsed.schemaVersion).toBe(1);
    expect(parsed.cases).toHaveLength(2);
    expect(parsed.verdict.passed).toBe(false);
    expect(parsed.summary.passRate).toBe(0.5);
    expect(await fs.readFile(paths.markdown, "utf8")).toContain("## Cases");
  });

  test("never stores a credential in the report body", async () => {
    const dir = await fs.mkdtemp(path.join(os.tmpdir(), "qakit-eval-secrets-"));
    const paths = { json: path.join(dir, "eval-report.json"), markdown: path.join(dir, "eval-report.md") };
    await writeReport(fixtureReport(), paths);

    const json = await fs.readFile(paths.json, "utf8");
    expect(json).not.toContain("sk-");
    expect(json).not.toContain("apiKey");
  });
});

describe("answer previews", () => {
  test("collapses whitespace and truncates long answers", () => {
    expect(previewAnswer("  a\n\nb  ")).toEqual({ answerPreview: "a b", answerTruncated: false });

    const long = "x".repeat(1000);
    const preview = previewAnswer(long);
    expect(preview.answerTruncated).toBe(true);
    expect(preview.answerPreview).toHaveLength(401);
    expect(preview.answerPreview.endsWith("…")).toBe(true);
  });
});
