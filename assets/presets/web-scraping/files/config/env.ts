import "dotenv/config";
import { z } from "zod";

const EnvSchema = z.object({
  TARGET_URL: z.string().url().default("https://example.com"),
  USER_AGENT: z.string().min(1).default("qakit-scraper/1.0"),
  RATE_LIMIT_MS: z.coerce.number().int().min(0).default(500),
  RENDER_JS: z
    .enum(["true", "false"])
    .default("false")
    .transform((v) => v === "true"),
  OUTPUT_FILE: z.string().min(1).default("output/records.jsonl"),
});

export type ScraperConfig = z.infer<typeof EnvSchema>;

export function getConfig(env: NodeJS.ProcessEnv = process.env): ScraperConfig {
  return EnvSchema.parse(env);
}
