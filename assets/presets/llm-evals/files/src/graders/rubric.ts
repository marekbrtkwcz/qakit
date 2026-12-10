import { z } from "zod";

export const RubricVerdictSchema = z.object({
  score: z.number().min(0).max(1),
  rationale: z.string().min(1),
});

export type RubricVerdict = z.infer<typeof RubricVerdictSchema>;

export interface RubricCriterion {
  name: string;
  description: string;
  minScore: number;
}

export function evaluateRubric(verdict: RubricVerdict, criterion: RubricCriterion): boolean {
  const parsed = RubricVerdictSchema.parse(verdict);
  return parsed.score >= criterion.minScore;
}
