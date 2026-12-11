// Runs INSIDE k6: no Node APIs, no npm packages, no .env loading here.
// k6 reads configuration only from __ENV, so callers pass it in explicitly.
export interface TestConfig {
  readonly baseUrl: string;
  readonly profile: string;
}

export function loadConfig(env: Record<string, string | undefined> = {}): TestConfig {
  return Object.freeze({
    baseUrl: env.BASE_URL?.trim() || "http://localhost:3000",
    profile: env.PROFILE?.trim() || "smoke",
  });
}

// k6 gives every VU its own JS runtime, so this is one instance per VU.
let instance: TestConfig | undefined;

export function getConfig(env: Record<string, string | undefined> = {}): TestConfig {
  if (!instance) {
    instance = loadConfig(env);
  }
  return instance;
}
