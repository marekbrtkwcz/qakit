import fs from "node:fs";
import { z } from "zod";

export const EvalCaseSchema = z.object({
  id: z.string().min(1),
  input: z.string().min(1),
  requiredTerms: z.array(z.string()).default([]),
  forbiddenTerms: z.array(z.string()).default([]),
  maxLatencyMs: z.number().positive().default(5000),
});

export type EvalCase = z.infer<typeof EvalCaseSchema>;

export interface EvalOutput {
  text: string;
  latencyMs: number;
}

export interface GradeResult {
  id: string;
  passed: boolean;
  reasons: string[];
}

export function loadDataset(jsonlPath: string): EvalCase[] {
  const lines = fs
    .readFileSync(jsonlPath, "utf8")
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
  return lines.map((line) => EvalCaseSchema.parse(JSON.parse(line)));
}

export function gradeDeterministic(evalCase: EvalCase, output: EvalOutput): GradeResult {
  const reasons: string[] = [];
  const lower = output.text.toLowerCase();

  for (const term of evalCase.requiredTerms) {
    if (!lower.includes(term.toLowerCase())) {
      reasons.push(`missing required term: ${term}`);
    }
  }
  for (const term of evalCase.forbiddenTerms) {
    if (lower.includes(term.toLowerCase())) {
      reasons.push(`contains forbidden term: ${term}`);
    }
  }
  if (output.latencyMs > evalCase.maxLatencyMs) {
    reasons.push(`latency ${output.latencyMs}ms exceeded budget ${evalCase.maxLatencyMs}ms`);
  }

  return { id: evalCase.id, passed: reasons.length === 0, reasons };
}

export function passRate(results: GradeResult[]): number {
  if (results.length === 0) return 0;
  const passed = results.filter((r) => r.passed).length;
  return passed / results.length;
}
