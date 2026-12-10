import fs from "node:fs";
import { z } from "zod";

export const EvalCaseSchema = z.object({
  id: z.string().min(1),
  input: z.string().min(1),
  requiredTerms: z.array(z.string()).default([]),
  forbiddenTerms: z.array(z.string()).default([]),
  maxLatencyMs: z.number().positive().default(5000),
  /** Case score (0..1) needed to count this case as passed; 1 means every check. */
  minScore: z.number().min(0).max(1).default(1),
  tags: z.array(z.string()).default([]),
});

export type EvalCase = z.infer<typeof EvalCaseSchema>;

export interface EvalOutput {
  text: string;
  latencyMs: number;
}

/** One deterministic assertion inside a case. */
export interface CheckResult {
  name: string;
  passed: boolean;
  /** What went wrong (or right), phrased for the report. */
  detail: string;
}

export interface GradeResult {
  id: string;
  passed: boolean;
  reasons: string[];
}

/** A case verdict with its score, so thresholds can weigh partial answers. */
export interface CaseScore extends GradeResult {
  score: number;
  minScore: number;
  checks: CheckResult[];
}

export function loadDataset(jsonlPath: string): EvalCase[] {
  const lines = fs
    .readFileSync(jsonlPath, "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);

  const cases = lines.map((line, index) => {
    const lineNumber = index + 1;
    let raw: unknown;
    try {
      raw = JSON.parse(line);
    } catch (error) {
      throw new Error(`${jsonlPath}:${lineNumber}: invalid JSON (${messageOf(error)})`);
    }
    const parsed = EvalCaseSchema.safeParse(raw);
    if (!parsed.success) {
      throw new Error(
        `${jsonlPath}:${lineNumber}: invalid eval case (${parsed.error.issues.map((issue) => issue.message).join("; ")})`,
      );
    }
    return parsed.data;
  });

  assertUniqueIds(jsonlPath, cases);
  return cases;
}

function assertUniqueIds(jsonlPath: string, cases: EvalCase[]): void {
  const seen = new Set<string>();
  for (const evalCase of cases) {
    if (seen.has(evalCase.id)) {
      throw new Error(`${jsonlPath}: duplicate eval case id "${evalCase.id}"`);
    }
    seen.add(evalCase.id);
  }
}

/** Runs every Tier-1 invariant for one answer. */
export function runChecks(evalCase: EvalCase, output: EvalOutput): CheckResult[] {
  const checks: CheckResult[] = [];
  const lower = output.text.toLowerCase();
  const answer = output.text.trim();

  checks.push({
    name: "answer",
    passed: answer !== "",
    detail: answer === "" ? "empty answer" : "answer is not empty",
  });

  for (const term of evalCase.requiredTerms) {
    const present = lower.includes(term.toLowerCase());
    checks.push({
      name: `requires:${term}`,
      passed: present,
      detail: present ? `contains "${term}"` : `missing required term "${term}"`,
    });
  }

  for (const term of evalCase.forbiddenTerms) {
    const present = lower.includes(term.toLowerCase());
    checks.push({
      name: `forbids:${term}`,
      passed: !present,
      detail: present ? `contains forbidden term "${term}"` : `does not contain "${term}"`,
    });
  }

  checks.push({
    name: "latency",
    passed: output.latencyMs <= evalCase.maxLatencyMs,
    detail: `latency ${Math.round(output.latencyMs)}ms (budget ${evalCase.maxLatencyMs}ms)`,
  });

  return checks;
}

/** Scores a case: the share of passing checks, gated by the case's minScore. */
export function gradeCase(evalCase: EvalCase, output: EvalOutput): CaseScore {
  const checks = runChecks(evalCase, output);
  const passedChecks = checks.filter((check) => check.passed).length;
  const score = checks.length === 0 ? 0 : Math.round((passedChecks / checks.length) * 1000) / 1000;
  const reasons = checks.filter((check) => !check.passed).map((check) => check.detail);

  return {
    id: evalCase.id,
    score,
    minScore: evalCase.minScore,
    passed: score >= evalCase.minScore,
    reasons,
    checks,
  };
}

/** Binary view of a case, kept for callers that only need pass/fail. */
export function gradeDeterministic(evalCase: EvalCase, output: EvalOutput): GradeResult {
  const scored = gradeCase(evalCase, output);
  return { id: scored.id, passed: scored.passed, reasons: scored.reasons };
}

export function passRate(results: GradeResult[]): number {
  if (results.length === 0) return 0;
  const passed = results.filter((result) => result.passed).length;
  return passed / results.length;
}

export function meanScore(results: CaseScore[]): number {
  if (results.length === 0) return 0;
  return results.reduce((total, result) => total + result.score, 0) / results.length;
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
