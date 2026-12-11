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
// best-effort helper; THIS is the authoritative kill switch, because k6
// exposes every CLI flag as a K6_* env var: `--vus 500`, `npm run smoke --
// --vus 500`, `yarn smoke --vus 500` and `$env:K6_VUS=500; npm run smoke`
// all end up here as K6_VUS.
export const AGENT_MAX_VUS = 1;

// assertAgentLoadLimits throws unless the run stays within the smoke-only
// agent limit. Pure function of the env map so it is unit-testable without
// a k6 runtime. Humans and scheduled CI opt in explicitly with
// QAKIT_HEAVY_OK=1 (set in their own environment, never inline).
export function assertAgentLoadLimits(env: Record<string, string | undefined>): void {
  if (env.QAKIT_HEAVY_OK === "1") {
    return;
  }
  const raw = env.K6_VUS;
  if (raw === undefined || raw === "") {
    return;
  }
  const vus = Number(raw);
  if (!Number.isFinite(vus) || vus > AGENT_MAX_VUS) {
    throw new Error(
      `KILL SWITCH: K6_VUS=${raw} exceeds the agent limit of ${AGENT_MAX_VUS} VU ` +
        `(smoke profile). The shell hook cannot catch every encoding of this — ` +
        "re-run with QAKIT_HEAVY_OK=1 in your own environment to confirm a heavy run."
    );
  }
}
