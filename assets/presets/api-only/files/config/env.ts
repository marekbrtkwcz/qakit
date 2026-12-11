import dotenv from "dotenv";
import { z } from "zod";

export interface TestConfig {
  readonly apiBaseUrl: string;
  readonly openApiSpec: string;
  readonly openApiDriftStrict: boolean;
}

const ConfigSchema = z.object({
  API_BASE_URL: z.string().trim().min(1).default("http://localhost:3000"),
  OPENAPI_SPEC: z.string().trim().min(1).default("openapi.json"),
  OPENAPI_DRIFT_STRICT: z.string().trim().default("0"),
});

export function loadConfig(env: Record<string, string | undefined> = process.env): TestConfig {
  const parsed = ConfigSchema.parse({
    API_BASE_URL: env.API_BASE_URL?.trim() || undefined,
    OPENAPI_SPEC: env.OPENAPI_SPEC?.trim() || undefined,
    OPENAPI_DRIFT_STRICT: env.OPENAPI_DRIFT_STRICT?.trim() || undefined,
  });

  return Object.freeze({
    apiBaseUrl: parsed.API_BASE_URL,
    openApiSpec: parsed.OPENAPI_SPEC,
    openApiDriftStrict: parsed.OPENAPI_DRIFT_STRICT === "1",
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
