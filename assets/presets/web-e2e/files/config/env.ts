import dotenv from "dotenv";
import { z } from "zod";

export interface TestConfig {
  readonly baseUrl: string;
  readonly authApiUrl: string;
  readonly authUserEmail: string;
  readonly authUserPassword: string;
  readonly a11yRoutes: readonly string[];
  readonly ci: boolean;
}

const ConfigSchema = z.object({
  BASE_URL: z.string().trim().min(1).default("http://localhost:3000"),
  AUTH_API_URL: z.string().trim().default(""),
  AUTH_USER_EMAIL: z.string().trim().default(""),
  AUTH_USER_PASSWORD: z.string().trim().default(""),
  QAKIT_A11Y_ROUTES: z.string().trim().default("/"),
  CI: z.string().optional(),
});

export function loadConfig(env: Record<string, string | undefined> = process.env): TestConfig {
  const parsed = ConfigSchema.parse({
    BASE_URL: env.BASE_URL?.trim() || undefined,
    AUTH_API_URL: env.AUTH_API_URL?.trim() || undefined,
    AUTH_USER_EMAIL: env.AUTH_USER_EMAIL?.trim() || undefined,
    AUTH_USER_PASSWORD: env.AUTH_USER_PASSWORD?.trim() || undefined,
    QAKIT_A11Y_ROUTES: env.QAKIT_A11Y_ROUTES?.trim() || undefined,
    CI: env.CI,
  });
  const routes = parsed.QAKIT_A11Y_ROUTES.split(",")
    .map((route) => route.trim())
    .filter(Boolean);

  return Object.freeze({
    baseUrl: parsed.BASE_URL,
    authApiUrl: parsed.AUTH_API_URL,
    authUserEmail: parsed.AUTH_USER_EMAIL,
    authUserPassword: parsed.AUTH_USER_PASSWORD,
    a11yRoutes: Object.freeze(routes.length > 0 ? routes : ["/"]),
    ci: Boolean(parsed.CI),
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
