import { z } from "zod";

export const HealthContractSchema = z.object({
  status: z.enum(["ok", "degraded"]),
});

export type HealthContract = z.infer<typeof HealthContractSchema>;
