import { z } from "zod";

export const CaseResultSchema = z.object({
  name: z.string().min(1),
  status: z.enum(["passed", "failed", "skipped"]),
  durationMs: z.number().nonnegative(),
});

export const SuiteReportSchema = z.array(CaseResultSchema);

export type CaseResult = z.infer<typeof CaseResultSchema>;

export interface SuiteSummary {
  total: number;
  passed: number;
  failed: number;
  skipped: number;
  durationMs: number;
  ok: boolean;
}

export function summarizeSuite(raw: unknown): SuiteSummary {
  const cases = SuiteReportSchema.parse(raw);
  let passed = 0;
  let failed = 0;
  let skipped = 0;
  let durationMs = 0;

  for (const c of cases) {
    durationMs += c.durationMs;
    if (c.status === "passed") passed++;
    else if (c.status === "failed") failed++;
    else skipped++;
  }

  return {
    total: cases.length,
    passed,
    failed,
    skipped,
    durationMs,
    ok: failed === 0,
  };
}
