import { z } from "zod";

// RFC 7807 / RFC 9457 Problem Details contract for 4xx/5xx API error responses.
export const ProblemDetailsSchema = z
  .object({
    type: z.string().min(1).optional(),
    title: z.string().min(1),
    status: z.number().int().min(400).max(599),
    detail: z.string().optional(),
    instance: z.string().optional(),
  })
  .passthrough();

export type ProblemDetails = z.infer<typeof ProblemDetailsSchema>;
