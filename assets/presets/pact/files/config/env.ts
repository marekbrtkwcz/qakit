import dotenv from "dotenv";

export interface TestConfig {
  readonly providerBaseUrl: string;
}

export function loadConfig(env: Record<string, string | undefined> = process.env): TestConfig {
  return Object.freeze({
    providerBaseUrl: env.PROVIDER_BASE_URL?.trim() || "",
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
