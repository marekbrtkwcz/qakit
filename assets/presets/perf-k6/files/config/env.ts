// k6-safe configuration module (no Node process or dotenv dependency).
export interface TestConfig {
  readonly baseUrl: string;
  readonly profile: string;
  readonly maxRegressionRatio: number;
}

export function loadConfig(env: Record<string, string | undefined> = {}): TestConfig {
  const rawRatio = Number(env.K6_MAX_REGRESSION_RATIO || "0.20");
  return Object.freeze({
    baseUrl: env.BASE_URL?.trim() || "http://localhost:3000",
    profile: env.PROFILE?.trim() || "smoke",
    maxRegressionRatio: Number.isFinite(rawRatio) && rawRatio > 0 ? rawRatio : 0.2,
  });
}

let instance: TestConfig | undefined;

export function getConfig(env: Record<string, string | undefined> = {}): TestConfig {
  if (!instance) {
    instance = loadConfig(env);
  }
  return instance;
}
