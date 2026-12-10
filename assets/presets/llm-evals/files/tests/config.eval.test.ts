import { describe, expect, test } from "vitest";
import { ConfigError } from "../src/env.js";
import { resolveProvider } from "../src/providers/index.js";
import { DEFAULT_THRESHOLDS, thresholdsFromEnv } from "../src/scoring/thresholds.js";

describe("provider selection (EVAL_PROVIDER)", () => {
  test("fails with an actionable message when nothing is configured", () => {
    expect(() => resolveProvider({ env: {} })).toThrow(ConfigError);
    expect(() => resolveProvider({ env: {} })).toThrow(/EVAL_TARGET_URL/);
  });

  test("an EVAL_TARGET_URL alone keeps the historical custom-target behaviour", () => {
    const provider = resolveProvider({ env: { EVAL_TARGET_URL: "http://127.0.0.1:9/eval" } });
    expect(provider.kind).toBe("target");
    expect(provider.label).toContain("http://127.0.0.1:9/eval");
  });

  test("rejects an unknown provider name", () => {
    expect(() => resolveProvider({ env: { EVAL_PROVIDER: "gemini" } })).toThrow(/must be openai, anthropic or target/);
  });

  test("openai requires a model id and a key", () => {
    expect(() => resolveProvider({ env: { EVAL_PROVIDER: "openai" } })).toThrow(/EVAL_API_KEY/);
    expect(() =>
      resolveProvider({ env: { EVAL_PROVIDER: "openai", EVAL_API_KEY: "sk-test", EVAL_MODEL: "  " } }),
    ).toThrow(/EVAL_MODEL/);
  });

  test("openai accepts vendor key variables and a custom base URL", () => {
    const provider = resolveProvider({
      env: { EVAL_PROVIDER: "openai", OPENAI_API_KEY: "sk-openai", EVAL_MODEL: "gpt-4o-mini" },
    });
    expect(provider.kind).toBe("openai");
    expect(provider.model).toBe("gpt-4o-mini");
    expect(provider.label).toContain("https://api.openai.com/v1");
    expect(provider.label).not.toContain("sk-openai");

    const mistral = resolveProvider({
      env: {
        EVAL_PROVIDER: "openai",
        MISTRAL_API_KEY: "sk-mistral",
        EVAL_MODEL: "mistral-small-latest",
        EVAL_API_BASE_URL: "https://api.mistral.ai/v1",
      },
    });
    expect(mistral.label).toContain("https://api.mistral.ai/v1");
  });

  test("anthropic defaults to its own endpoint and key variable", () => {
    const provider = resolveProvider({
      env: { EVAL_PROVIDER: "anthropic", ANTHROPIC_API_KEY: "sk-ant", EVAL_MODEL: "claude-3-5-haiku-20241022" },
    });
    expect(provider.kind).toBe("anthropic");
    expect(provider.label).toContain("https://api.anthropic.com/v1");
  });

  test("numeric settings are validated with the variable name in the message", () => {
    expect(() =>
      resolveProvider({ env: { EVAL_TARGET_URL: "http://x", EVAL_TIMEOUT_MS: "soon" } }),
    ).toThrow(/EVAL_TIMEOUT_MS/);
    expect(() => resolveProvider({ env: { EVAL_TARGET_URL: "http://x", EVAL_MAX_RETRIES: "-1" } })).toThrow(
      /EVAL_MAX_RETRIES/,
    );
    expect(() =>
      resolveProvider({ env: { EVAL_TARGET_URL: "http://x", EVAL_TEMPERATURE: "3" } }),
    ).toThrow(/EVAL_TEMPERATURE/);
  });
});

describe("threshold configuration", () => {
  test("defaults are explicit and documented", () => {
    expect(thresholdsFromEnv({})).toEqual(DEFAULT_THRESHOLDS);
    expect(DEFAULT_THRESHOLDS.minPassRate).toBeGreaterThan(0);
    expect(DEFAULT_THRESHOLDS.maxP95LatencyMs).toBe(0);
  });

  test("reads overrides", () => {
    expect(
      thresholdsFromEnv({ EVAL_MIN_PASS_RATE: "1", EVAL_MIN_MEAN_SCORE: "0.95", EVAL_MAX_P95_LATENCY_MS: "2500" }),
    ).toEqual({ minPassRate: 1, minMeanScore: 0.95, maxP95LatencyMs: 2500 });
  });

  test("a pass rate outside 0..1 is rejected instead of silently clamped", () => {
    expect(() => thresholdsFromEnv({ EVAL_MIN_PASS_RATE: "90" })).toThrow(/EVAL_MIN_PASS_RATE/);
  });
});
