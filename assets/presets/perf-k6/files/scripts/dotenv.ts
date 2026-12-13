import dotenv from "dotenv";

// Only these .env keys ever reach k6. `k6 run` exposes the whole process
// environment as __ENV, so forwarding everything would let a .env file lift the
// kill switch (QAKIT_HEAVY_OK) or reshape the load (K6_VUS, K6_STAGES, PROFILE).
export const FORWARDED_KEYS = ["BASE_URL"] as const;

type Env = Record<string, string | undefined>;

/** Adds allowlisted .env values to env; a non-empty real variable always wins. */
export function withDotenv(env: Env, dotenvSource: string): Env {
  const fromFile = dotenv.parse(dotenvSource);
  const merged: Env = { ...env };
  for (const key of FORWARDED_KEYS) {
    const value = fromFile[key]?.trim();
    if (!merged[key]?.trim() && value) {
      merged[key] = value;
    }
  }
  return merged;
}
