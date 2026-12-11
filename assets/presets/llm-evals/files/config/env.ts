import dotenv from "dotenv";
import { z } from "zod";

export interface TestConfig {
  readonly live: boolean;
  readonly provider: string;
  readonly model: string;
  readonly apiBaseUrl: string;
  readonly targetUrl: string;
  readonly systemPrompt: string;
  readonly reportPath: string;
  readonly reportMarkdownPath: string;
}

const ConfigSchema = z.object({
  EVAL_LIVE: z.string().trim().default("0"),
  EVAL_PROVIDER: z.string().trim().default(""),
  EVAL_MODEL: z.string().trim().default(""),
  EVAL_API_BASE_URL: z.string().trim().default(""),
  EVAL_TARGET_URL: z.string().trim().default(""),
  EVAL_SYSTEM_PROMPT: z.string().trim().default(""),
  EVAL_REPORT_PATH: z.string().trim().min(1).default("eval-report.json"),
  EVAL_REPORT_MARKDOWN_PATH: z.string().trim().min(1).default("eval-report.md"),
});

export function loadConfig(env: Record<string, string | undefined> = process.env): TestConfig {
  const parsed = ConfigSchema.parse({
    EVAL_LIVE: env.EVAL_LIVE?.trim() || undefined,
    EVAL_PROVIDER: env.EVAL_PROVIDER?.trim() || undefined,
    EVAL_MODEL: env.EVAL_MODEL?.trim() || undefined,
    EVAL_API_BASE_URL: env.EVAL_API_BASE_URL?.trim() || undefined,
    EVAL_TARGET_URL: env.EVAL_TARGET_URL?.trim() || undefined,
    EVAL_SYSTEM_PROMPT: env.EVAL_SYSTEM_PROMPT?.trim() || undefined,
    EVAL_REPORT_PATH: env.EVAL_REPORT_PATH?.trim() || undefined,
    EVAL_REPORT_MARKDOWN_PATH: env.EVAL_REPORT_MARKDOWN_PATH?.trim() || undefined,
  });

  return Object.freeze({
    live: parsed.EVAL_LIVE === "1",
    provider: parsed.EVAL_PROVIDER,
    model: parsed.EVAL_MODEL,
    apiBaseUrl: parsed.EVAL_API_BASE_URL,
    targetUrl: parsed.EVAL_TARGET_URL,
    systemPrompt: parsed.EVAL_SYSTEM_PROMPT,
    reportPath: parsed.EVAL_REPORT_PATH,
    reportMarkdownPath: parsed.EVAL_REPORT_MARKDOWN_PATH,
  });
}

let instance: TestConfig | undefined;

export function getConfig(): TestConfig {
  if (!instance) {
    dotenv.config({ quiet: true });
    instance = loadConfig();
  }
  return instance;
}

export function resetConfigForTests(): void {
  instance = undefined;
}
