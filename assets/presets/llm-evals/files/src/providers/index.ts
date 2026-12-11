import { ConfigError, type EnvSource, envValue, firstEnvValue, numberEnv, requiredEnv } from "../env.js";
import { createAnthropicProvider } from "./anthropic.js";
import { createOpenAIProvider } from "./openai.js";
import { createTargetProvider } from "./target.js";
import type { Provider } from "./types.js";

export type ProviderKind = "openai" | "anthropic" | "target";

export interface ResolveProviderOptions {
  /** Environment bag (defaults to process.env). Tests pass a literal object. */
  env?: EnvSource;
  /** Retry backoff override in ms (0 makes tests instant). */
  retryDelayMs?: number;
}

const DEFAULT_OPENAI_BASE_URL = "https://api.openai.com/v1";
const DEFAULT_ANTHROPIC_BASE_URL = "https://api.anthropic.com/v1";
const DEFAULT_TIMEOUT_MS = 30_000;
const DEFAULT_MAX_RETRIES = 2;
// Anthropic counts thinking tokens against max_tokens, so the default must
// leave headroom above the visible answer; EVAL_MAX_TOKENS overrides it.
const DEFAULT_MAX_TOKENS = 4096;

/**
 * Builds the provider named by EVAL_PROVIDER from environment variables. Nothing
 * is sent over the network here: misconfiguration surfaces as ConfigError before
 * the first (paid) request.
 */
export function resolveProvider(options: ResolveProviderOptions = {}): Provider {
  const env = options.env ?? process.env;
  const kind = resolveProviderKind(env);
  const http = {
    timeoutMs: numberEnv(env, "EVAL_TIMEOUT_MS", { fallback: DEFAULT_TIMEOUT_MS, min: 1, integer: true }),
    maxRetries: numberEnv(env, "EVAL_MAX_RETRIES", { fallback: DEFAULT_MAX_RETRIES, min: 0, integer: true }),
    retryDelayMs: options.retryDelayMs,
  };
  // Temperature is opt-in: Anthropic rejects an explicit temperature: 0 with
  // HTTP 400 on current Claude models, so it is only sent when EVAL_TEMPERATURE
  // is set. OpenAI-compatible endpoints keep the historical default of 0.
  const temperatureRaw = envValue(env, "EVAL_TEMPERATURE");
  const temperature = temperatureRaw === "" ? undefined : numberEnv(env, "EVAL_TEMPERATURE", { fallback: 0, min: 0, max: 2 });

  switch (kind) {
    case "target": {
      const url = envValue(env, "EVAL_TARGET_URL");
      if (url === "") {
        throw new ConfigError("EVAL_PROVIDER=target requires EVAL_TARGET_URL pointing at the system under test");
      }
      return createTargetProvider({ url, ...http });
    }
    case "openai": {
      const apiKey = firstEnvValue(env, "EVAL_API_KEY", "OPENAI_API_KEY", "MISTRAL_API_KEY");
      if (apiKey === undefined) {
        throw new ConfigError(
          "EVAL_PROVIDER=openai requires EVAL_API_KEY (or OPENAI_API_KEY / MISTRAL_API_KEY); the key is never written to the report",
        );
      }
      return createOpenAIProvider({
        model: requiredEnv(env, "EVAL_MODEL", "for EVAL_PROVIDER=openai (pin the model id)"),
        apiKey,
        baseUrl: firstEnvValue(env, "EVAL_API_BASE_URL") ?? DEFAULT_OPENAI_BASE_URL,
        temperature: temperature ?? 0,
        ...http,
      });
    }
    case "anthropic": {
      const apiKey = firstEnvValue(env, "EVAL_API_KEY", "ANTHROPIC_API_KEY");
      if (apiKey === undefined) {
        throw new ConfigError("EVAL_PROVIDER=anthropic requires EVAL_API_KEY (or ANTHROPIC_API_KEY)");
      }
      return createAnthropicProvider({
        model: requiredEnv(env, "EVAL_MODEL", "for EVAL_PROVIDER=anthropic (pin the model id)"),
        apiKey,
        baseUrl: firstEnvValue(env, "EVAL_API_BASE_URL") ?? DEFAULT_ANTHROPIC_BASE_URL,
        temperature,
        maxTokens: numberEnv(env, "EVAL_MAX_TOKENS", { fallback: DEFAULT_MAX_TOKENS, min: 1, integer: true }),
        ...http,
      });
    }
  }
}

function resolveProviderKind(env: EnvSource): ProviderKind {
  const raw = envValue(env, "EVAL_PROVIDER").toLowerCase();
  if (raw === "") {
    // A configured system under test keeps the historical behaviour.
    if (envValue(env, "EVAL_TARGET_URL") !== "") {
      return "target";
    }
    throw new ConfigError(
      "EVAL_PROVIDER is not set and EVAL_TARGET_URL is empty: set EVAL_PROVIDER=openai|anthropic|target (see AGENTS.md)",
    );
  }
  if (raw === "openai" || raw === "anthropic" || raw === "target") {
    return raw;
  }
  throw new ConfigError(`EVAL_PROVIDER must be openai, anthropic or target (got "${raw}")`);
}
