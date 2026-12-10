import { type CaseScore, type EvalCase, type EvalOutput, gradeCase, loadDataset } from "./graders/deterministic.js";
import { type ChatMessage, isFatalProviderError, type Provider } from "./providers/types.js";
import {
  buildReport,
  type CaseReportRow,
  type EvalReport,
  type ReportPaths,
  previewAnswer,
  toConsoleLines,
  writeReport,
} from "./report/report.js";
import { type EvalSummary, evaluateThresholds, type ScoredCase, summarise, type Thresholds } from "./scoring/thresholds.js";

export interface RunEvalSuiteOptions {
  datasetPath: string;
  provider: Provider;
  thresholds: Thresholds;
  /** Where the JSON and Markdown reports land; omit to skip writing (unit tests). */
  reportPaths?: ReportPaths;
  /** Optional system prompt prepended to every case. */
  systemPrompt?: string;
  /** Clock override so tests get stable timestamps. */
  now?: () => Date;
}

export interface RunEvalOutcome {
  report: EvalReport;
  passed: boolean;
  /** Human-readable lines; the caller decides whether to print them. */
  consoleLines: string[];
  written?: ReportPaths;
}

/**
 * Runs the dataset against the provider, grades every answer, applies the
 * thresholds and writes the report. Cases run sequentially on purpose: a latency
 * budget measured under self-inflicted concurrency is not a latency budget.
 */
export async function runEvalSuite(options: RunEvalSuiteOptions): Promise<RunEvalOutcome> {
  const startedAt = options.now?.() ?? new Date();
  const startedMs = Date.now();
  const cases = loadDataset(options.datasetPath);

  const scored: ScoredCase[] = [];
  const rows: CaseReportRow[] = [];
  const usage = { inputTokens: 0, outputTokens: 0 };
  let model = options.provider.model;
  const providerLabel = options.provider.label;

  for (const evalCase of cases) {
    let score: CaseScore;
    let answer = "";
    let latencyMs = 0;

    try {
      const result = await options.provider.generate({
        messages: buildMessages(evalCase, options.systemPrompt),
        caseId: evalCase.id,
      });
      model = result.model;
      answer = result.text;
      latencyMs = result.latencyMs;
      usage.inputTokens += result.usage?.inputTokens ?? 0;
      usage.outputTokens += result.usage?.outputTokens ?? 0;
      const output: EvalOutput = { text: result.text, latencyMs: result.latencyMs };
      score = gradeCase(evalCase, output);
    } catch (error) {
      if (isFatalProviderError(error)) {
        // A bad key or model would fail every remaining case identically: stop and
        // surface the configuration error instead of burning the dataset.
        throw error;
      }
      score = providerFailureScore(evalCase, error);
    }

    scored.push({ passed: score.passed, score: score.score, latencyMs });
    const preview = previewAnswer(answer);
    rows.push({
      id: score.id,
      passed: score.passed,
      score: score.score,
      minScore: score.minScore,
      latencyMs,
      checks: score.checks,
      reasons: score.reasons,
      answerPreview: preview.answerPreview,
      answerTruncated: preview.answerTruncated,
    });
  }

  const summary: EvalSummary = summarise(scored, usage);

  const verdict = evaluateThresholds(summary, options.thresholds);
  const report = buildReport({
    run: {
      startedAt: startedAt.toISOString(),
      durationMs: Date.now() - startedMs,
      provider: providerLabel,
      model,
      dataset: options.datasetPath,
    },
    summary,
    thresholds: options.thresholds,
    verdict,
    cases: rows,
  });

  const written = options.reportPaths === undefined ? undefined : await writeReport(report, options.reportPaths);

  return { report, passed: report.verdict.passed, consoleLines: toConsoleLines(report), written };
}

function buildMessages(evalCase: EvalCase, systemPrompt?: string): ChatMessage[] {
  const messages: ChatMessage[] = [];
  if (systemPrompt !== undefined && systemPrompt.trim() !== "") {
    messages.push({ role: "system", content: systemPrompt.trim() });
  }
  messages.push({ role: "user", content: evalCase.input });
  return messages;
}

function providerFailureScore(evalCase: EvalCase, error: unknown): CaseScore {
  const detail = error instanceof Error ? error.message : String(error);
  return {
    id: evalCase.id,
    score: 0,
    minScore: evalCase.minScore,
    passed: false,
    reasons: [`provider error: ${detail}`],
    checks: [{ name: "provider", passed: false, detail }],
  };
}
