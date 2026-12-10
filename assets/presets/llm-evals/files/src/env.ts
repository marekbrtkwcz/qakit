/** Environment bag: process.env, or a literal object in tests. */
export interface EnvSource {
  [key: string]: string | undefined;
}

/** A missing or malformed environment variable, reported before any spend. */
export class ConfigError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ConfigError";
  }
}

export function envValue(env: EnvSource, name: string): string {
  return (env[name] ?? "").trim();
}

/** First non-empty value, so EVAL_API_KEY can fall back to a vendor variable. */
export function firstEnvValue(env: EnvSource, ...names: string[]): string | undefined {
  for (const name of names) {
    const value = envValue(env, name);
    if (value !== "") {
      return value;
    }
  }
  return undefined;
}

export function requiredEnv(env: EnvSource, name: string, hint: string): string {
  const value = envValue(env, name);
  if (value === "") {
    throw new ConfigError(`${name} is required ${hint}`);
  }
  return value;
}

export interface NumberEnvOptions {
  fallback: number;
  min: number;
  max?: number;
  integer?: boolean;
}

export function numberEnv(env: EnvSource, name: string, options: NumberEnvOptions): number {
  const raw = envValue(env, name);
  if (raw === "") {
    return options.fallback;
  }
  const value = Number(raw);
  const range = options.max === undefined ? `>= ${options.min}` : `between ${options.min} and ${options.max}`;
  if (!Number.isFinite(value) || (options.integer === true && !Number.isInteger(value))) {
    throw new ConfigError(`${name} must be ${options.integer === true ? "an integer" : "a number"} ${range} (got "${raw}")`);
  }
  if (value < options.min || (options.max !== undefined && value > options.max)) {
    throw new ConfigError(`${name} must be ${range} (got "${raw}")`);
  }
  return value;
}
