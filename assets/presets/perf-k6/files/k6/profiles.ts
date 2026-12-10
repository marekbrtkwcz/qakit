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
