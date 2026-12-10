import fs from "node:fs/promises";
import path from "node:path";
import type { CheckResult } from "../graders/deterministic.js";
import type { EvalSummary, ThresholdVerdict, Thresholds } from "../scoring/thresholds.js";

/** Answers are quoted in the report, but never in full: a report is not a log. */
const ANSWER_PREVIEW_CHARS = 400;

export interface CaseReportRow {
  id: string;
  passed: boolean;
  score: number;
  minScore: number;
  latencyMs: number;
  checks: CheckResult[];
  reasons: string[];
  answerPreview: string;
  answerTruncated: boolean;
}

export interface ReportRunInfo {
  startedAt: string;
  durationMs: number;
  /** Provider identity without credentials, e.g. "openai-compatible:gpt-4o-mini @ …". */
  provider: string;
  model: string;
  dataset: string;
}

export interface EvalReport {
  schemaVersion: 1;
  run: ReportRunInfo;
  summary: EvalSummary;
  thresholds: Thresholds;
  verdict: ThresholdVerdict;
  cases: CaseReportRow[];
}

export interface BuildReportInput {
  run: ReportRunInfo;
  summary: EvalSummary;
  thresholds: Thresholds;
  verdict: ThresholdVerdict;
  cases: CaseReportRow[];
}

export function buildReport(input: BuildReportInput): EvalReport {
  return {
    schemaVersion: 1,
    run: input.run,
    summary: input.summary,
    thresholds: input.thresholds,
    verdict: input.verdict,
    cases: input.cases,
  };
}

export function previewAnswer(answer: string): { answerPreview: string; answerTruncated: boolean } {
  const collapsed = answer.replace(/\s+/g, " ").trim();
  if (collapsed.length <= ANSWER_PREVIEW_CHARS) {
    return { answerPreview: collapsed, answerTruncated: false };
  }
  return { answerPreview: `${collapsed.slice(0, ANSWER_PREVIEW_CHARS)}…`, answerTruncated: true };
}

export interface ReportPaths {
  json: string;
  markdown: string;
}

/** Writes both artefacts, creating directories as needed. */
export async function writeReport(report: EvalReport, paths: ReportPaths): Promise<ReportPaths> {
  await fs.mkdir(path.dirname(path.resolve(paths.json)), { recursive: true });
  await fs.mkdir(path.dirname(path.resolve(paths.markdown)), { recursive: true });
  await fs.writeFile(paths.json, `${JSON.stringify(report, null, 2)}\n`, "utf8");
  await fs.writeFile(paths.markdown, toMarkdown(report), "utf8");
  return paths;
}

export function toMarkdown(report: EvalReport): string {
  const lines: string[] = [];
  const { summary, thresholds, verdict, run } = report;

  lines.push("# LLM evaluation report", "");
  lines.push(`- **Verdict:** ${verdict.passed ? "PASS" : "FAIL"}`);
  lines.push(`- **Provider:** \`${run.provider}\` (model \`${run.model}\`)`);
  lines.push(`- **Dataset:** \`${run.dataset}\``);
  lines.push(`- **Started:** ${run.startedAt} (${run.durationMs}ms)`);
  lines.push(
    `- **Cases:** ${summary.passed}/${summary.cases} passed (pass rate ${share(summary.passRate)}, mean score ${summary.meanScore.toFixed(3)})`,
  );
  lines.push(`- **p95 latency:** ${Math.round(summary.p95LatencyMs)}ms`);
  if (summary.inputTokens + summary.outputTokens > 0) {
    lines.push(`- **Tokens:** ${summary.inputTokens} in / ${summary.outputTokens} out`);
  }
  lines.push("");
  lines.push(
    `Thresholds: pass rate ≥ ${share(thresholds.minPassRate)}, mean score ≥ ${thresholds.minMeanScore.toFixed(3)}` +
      (thresholds.maxP95LatencyMs > 0 ? `, p95 latency ≤ ${thresholds.maxP95LatencyMs}ms` : ""),
  );
  lines.push("");

  if (!verdict.passed) {
    lines.push("## Threshold failures");
    lines.push("");
    for (const failure of verdict.failures) {
      lines.push(`- ${failure}`);
    }
    lines.push("");
  }

  lines.push("## Cases");
  lines.push("");
  lines.push("| Case | Verdict | Score | Latency | Notes |");
  lines.push("| --- | --- | --- | --- | --- |");
  for (const row of report.cases) {
    const notes = row.reasons.length === 0 ? "all checks passed" : row.reasons.join("; ");
    lines.push(
      `| \`${row.id}\` | ${row.passed ? "pass" : "FAIL"} | ${row.score.toFixed(3)} / ${row.minScore.toFixed(3)} | ${Math.round(row.latencyMs)}ms | ${escapeCell(notes)} |`,
    );
  }
  lines.push("");

  const failing = report.cases.filter((row) => !row.passed);
  if (failing.length > 0) {
    lines.push("## Failing answers");
    lines.push("");
    for (const row of failing) {
      lines.push(`### \`${row.id}\``, "");
      for (const check of row.checks.filter((entry) => !entry.passed)) {
        lines.push(`- **${check.name}:** ${check.detail}`);
      }
      lines.push("", `> ${row.answerPreview}${row.answerTruncated ? " (truncated)" : ""}`, "");
    }
  }

  return `${lines.join("\n").trimEnd()}\n`;
}

/** Console summary: one line per case, then the verdict (stdout stays pipeable). */
export function toConsoleLines(report: EvalReport): string[] {
  const lines = report.cases.map((row) => {
    const badge = row.passed ? "PASS" : "FAIL";
    const notes = row.reasons.length === 0 ? "" : ` — ${row.reasons.join("; ")}`;
    return `${badge} ${row.id} score=${row.score.toFixed(3)} latency=${Math.round(row.latencyMs)}ms${notes}`;
  });

  const { summary, verdict } = report;
  lines.push(
    `summary cases=${summary.cases} passed=${summary.passed} failed=${summary.failed} ` +
      `passRate=${share(summary.passRate)} meanScore=${summary.meanScore.toFixed(3)} p95=${Math.round(summary.p95LatencyMs)}ms`,
  );
  if (verdict.passed) {
    lines.push("verdict: PASS (thresholds met)");
  } else {
    lines.push(`verdict: FAIL — ${verdict.failures.join("; ")}`);
  }
  return lines;
}

function share(value: number): string {
  return `${(value * 100).toFixed(1)}%`;
}

function escapeCell(value: string): string {
  return value.replace(/\|/g, "\\|");
}
