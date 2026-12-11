import type { Options } from "k6/options";

export type ProfileName = "smoke" | "load" | "stress" | "spike" | "soak";

export const profiles: Record<ProfileName, Options> = {
  smoke: {
    vus: 1,
    duration: "10s",
  },
  load: {
    stages: [
      { duration: "1m", target: 20 },
      { duration: "3m", target: 20 },
      { duration: "1m", target: 0 },
    ],
  },
  stress: {
    stages: [
      { duration: "2m", target: 50 },
      { duration: "3m", target: 100 },
      { duration: "1m", target: 0 },
    ],
  },
  spike: {
    stages: [
      { duration: "30s", target: 10 },
      { duration: "1m", target: 150 },
      { duration: "30s", target: 0 },
    ],
  },
  soak: {
    stages: [
      { duration: "2m", target: 25 },
      { duration: "30m", target: 25 },
      { duration: "2m", target: 0 },
    ],
  },
};

export function selectProfile(name = "smoke"): Options {
  const key = (name || "smoke").toLowerCase() as ProfileName;
  const profile = profiles[key];
  if (!profile) {
    throw new Error(`Unknown k6 PROFILE "${name}". Expected one of: ${Object.keys(profiles).join(", ")}`);
  }
  // KILL SWITCH: profiles heavier than smoke never run without an explicit
  // human/CI opt-in. Pass -e QAKIT_HEAVY_OK=1 to confirm a heavy profile.
  if (key !== "smoke" && __ENV.QAKIT_HEAVY_OK !== "1") {
    throw new Error(
      `KILL SWITCH: profile "${key}" is heavier than smoke and QAKIT_HEAVY_OK is not set. ` +
        "Only humans or scheduled CI may run heavy profiles; re-run with -e QAKIT_HEAVY_OK=1 to confirm."
    );
  }
  return profile;
}

// Hard VU ceiling for agent runs. The hook (block-heavy-k6.sh) is only a
// best-effort helper; THIS is the authoritative kill switch. CLI flags do NOT
// reliably surface as K6_* env vars (--vus 3 / --stage 2s:3 do not), so the
// guard reads the FINAL resolved options via exec.test.options in setup().
export const AGENT_MAX_VUS = 1;

/** Minimal shape of k6's resolved options the guard needs (k6/execution). */
export interface ResolvedRunOptions {
  vus?: number;
  stages?: { duration?: string; target?: number }[];
}

// effectiveMaxVus computes the peak VU count of a resolved k6 options object:
// the highest stage target when stages are set, otherwise the vus value.
export function effectiveMaxVus(options: ResolvedRunOptions): number {
  let max = options.vus ?? 1;
  for (const stage of options.stages ?? []) {
    if (typeof stage.target === "number" && stage.target > max) {
      max = stage.target;
    }
  }
  return max;
}

// assertAgentLoadLimits throws unless the run stays within the smoke-only
// agent limit. Pure function of the resolved options + env, so it is
// unit-testable without a k6 runtime. Humans and scheduled CI opt in
// explicitly with QAKIT_HEAVY_OK=1 (set in their own environment, never inline).
export function assertAgentLoadLimits(options: ResolvedRunOptions, env: Record<string, string | undefined>): void {
  if (env.QAKIT_HEAVY_OK === "1") {
    return;
  }
  // Belt: an explicit K6_VUS env var is still honored when present.
  const rawEnvVus = env.K6_VUS;
  const envVus = rawEnvVus === undefined || rawEnvVus === "" ? 0 : Number(rawEnvVus);
  const maxVus = Math.max(effectiveMaxVus(options), Number.isFinite(envVus) ? envVus : 0);
  if (maxVus > AGENT_MAX_VUS) {
    throw new Error(
      `KILL SWITCH: resolved run peaks at ${maxVus} VU, exceeding the agent limit of ${AGENT_MAX_VUS} VU ` +
        `(smoke profile). This covers --vus, --stage and K6_STAGES/K6_VUS alike — ` +
        "re-run with QAKIT_HEAVY_OK=1 in your own environment to confirm a heavy run."
    );
  }
}
