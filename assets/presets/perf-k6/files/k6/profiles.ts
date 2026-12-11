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

// Hard limits for agent runs. The hook (block-heavy-k6.sh) is only a
// best-effort helper; THIS is the authoritative kill switch. k6 nests the
// effective load inside options.scenarios (2.x style), and CLI flags do NOT
// surface as K6_* env vars, so the guard reads the FINAL resolved options
// via exec.test.options in setup().
export const AGENT_MAX_VUS = 1;
// `--vus 1 --duration 10h` is heavy too: cap wall-clock time and iterations.
export const AGENT_MAX_DURATION_S = 300; // 5m
export const AGENT_MAX_ITERATIONS = 1000;

/** One resolved k6 scenario (the load lives here, not at the top level). */
export interface ResolvedScenario {
  executor?: string;
  vus?: number;
  startVUs?: number;
  maxVUs?: number;
  preAllocatedVUs?: number;
  stages?: { duration?: string; target?: number }[];
  duration?: string;
  iterations?: number;
}

/** Minimal shape of k6's resolved options the guard needs (k6/execution). */
export interface ResolvedRunOptions {
  vus?: number;
  stages?: { duration?: string; target?: number }[];
  duration?: string;
  iterations?: number;
  scenarios?: Record<string, ResolvedScenario>;
}

// parseDurationS parses k6 duration strings ("500ms", "10s", "1m30s", "2h").
export function parseDurationS(raw: string | undefined): number {
  if (!raw) {
    return 0;
  }
  let total = 0;
  const re = /(\d+(?:\.\d+)?)(ms|s|m|h)/g;
  let matched = false;
  for (const m of raw.matchAll(re)) {
    matched = true;
    const value = Number(m[1]);
    const unit = m[2];
    total += unit === "ms" ? value / 1000 : unit === "s" ? value : unit === "m" ? value * 60 : value * 3600;
  }
  return matched ? total : 0;
}

// effectiveMaxVus computes the peak VU count of resolved options: scenario
// fields (vus/startVUs/maxVUs/preAllocatedVUs, stages[].target) plus the
// legacy top-level vus/stages.
export function effectiveMaxVus(options: ResolvedRunOptions): number {
  let max = options.vus ?? 1;
  const consider = (value: number | undefined) => {
    if (typeof value === "number" && Number.isFinite(value) && value > max) {
      max = value;
    }
  };
  for (const stage of options.stages ?? []) {
    consider(stage.target);
  }
  for (const scenario of Object.values(options.scenarios ?? {})) {
    consider(scenario.vus);
    consider(scenario.startVUs);
    consider(scenario.maxVUs);
    consider(scenario.preAllocatedVUs);
    for (const stage of scenario.stages ?? []) {
      consider(stage.target);
    }
  }
  return max;
}

// effectiveMaxDurationS / effectiveMaxIterations gather the same fields for
// time and iteration budgets. Stage durations ADD UP (a run's wall-clock time
// is the sum of its stages), so --stage 200s:1 --stage 200s:1 is 400s total.
export function effectiveMaxDurationS(options: ResolvedRunOptions): number {
  let max = parseDurationS(options.duration);
  for (const scenario of Object.values(options.scenarios ?? {})) {
    let stageSum = 0;
    for (const stage of scenario.stages ?? []) {
      stageSum += parseDurationS(stage.duration);
    }
    max = Math.max(max, parseDurationS(scenario.duration), stageSum);
  }
  return max;
}

export function effectiveMaxIterations(options: ResolvedRunOptions): number {
  let max = options.iterations ?? 0;
  for (const scenario of Object.values(options.scenarios ?? {})) {
    max = Math.max(max, scenario.iterations ?? 0);
  }
  return max;
}

// assertAgentLoadLimits throws unless the run stays within the smoke-only
// agent limits. Pure function of the resolved options + env, so it is
// unit-testable without a k6 runtime. EVERY k6 scenario file must call this
// from its setup() with exec.test.options — the hook cannot cover them all.
// Humans and scheduled CI opt in explicitly with QAKIT_HEAVY_OK=1 (set in
// their own environment, never inline).
export function assertAgentLoadLimits(options: ResolvedRunOptions, env: Record<string, string | undefined>): void {
  if (env.QAKIT_HEAVY_OK === "1") {
    return;
  }
  const rawEnvVus = env.K6_VUS;
  const envVus = rawEnvVus === undefined || rawEnvVus === "" ? 0 : Number(rawEnvVus);
  const maxVus = Math.max(effectiveMaxVus(options), Number.isFinite(envVus) ? envVus : 0);
  const maxDurationS = effectiveMaxDurationS(options);
  const maxIterations = effectiveMaxIterations(options);
  // Name only the limits that were actually exceeded.
  const exceeded: string[] = [];
  if (maxVus > AGENT_MAX_VUS) {
    exceeded.push(`vus ${maxVus} > ${AGENT_MAX_VUS}`);
  }
  if (maxDurationS > AGENT_MAX_DURATION_S) {
    exceeded.push(`duration ${maxDurationS}s > ${AGENT_MAX_DURATION_S}s`);
  }
  if (maxIterations > AGENT_MAX_ITERATIONS) {
    exceeded.push(`iterations ${maxIterations} > ${AGENT_MAX_ITERATIONS}`);
  }
  if (exceeded.length > 0) {
    throw new Error(
      `KILL SWITCH: resolved run exceeds the agent limits (${exceeded.join(", ")}); ` +
        "this covers --vus/--stage/K6_STAGES/K6_VUS and long durations alike — " +
        "re-run with QAKIT_HEAVY_OK=1 in your own environment to confirm a heavy run."
    );
  }
}
