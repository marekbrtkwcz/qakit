import { check, sleep } from "k6";
import { SharedArray } from "k6/data";
import http from "k6/http";
import type { Options } from "k6/options";
import { selectProfile } from "../profiles.ts";

interface TestUser {
  id: string;
  tier: string;
}

interface SetupData {
  baseUrl: string;
}

interface SummaryMetric {
  values?: Record<string, number>;
}

interface SummaryData {
  metrics?: Record<string, SummaryMetric>;
}

const users = new SharedArray<TestUser>("users", () => JSON.parse(open("../data/users.json")) as TestUser[]);

const profileName = __ENV.PROFILE || "smoke";
const profile = selectProfile(profileName);

export const options: Options = {
  ...profile,
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500"],
    checks: ["rate==1.0"],
  },
};

// Seed shared fixtures once before VUs start (never inside the hot VU loop).
export function setup(): SetupData {
  return {
    baseUrl: __ENV.BASE_URL || "http://localhost:3000",
  };
}

export default function (data: SetupData): void {
  const user = users[__VU % users.length];

  const res = http.get(`${data.baseUrl}/api/users/${user.id}`, {
    tags: { name: "GET /api/users/:id" },
  });

  // Never rely solely on status === 200: assert Content-Type and business payload fields.
  check(res, {
    "status is 200": (r) => r.status === 200,
    "content-type is JSON": (r) => String(r.headers["Content-Type"] || r.headers["content-type"] || "").includes("application/json"),
    "body contains user id and tier": (r) => {
      try {
        const body = r.json() as Partial<TestUser>;
        return typeof body.id === "string" && body.id.length > 0 && typeof body.tier === "string";
      } catch {
        return false;
      }
    },
  });

  sleep(1);
}

// Clean up any fixtures created in setup().
export function teardown(_data: SetupData): void {
  // Intentionally empty in starter template; delete setup-created records here.
}

// Export deterministic summary metrics for CI baseline comparison (npm run baseline:check).
export function handleSummary(data: SummaryData): Record<string, string> {
  const duration = data.metrics?.http_req_duration?.values ?? {};
  const failed = data.metrics?.http_req_failed?.values ?? {};
  const summary = {
    profile: profileName,
    http_req_duration_p95_ms: duration["p(95)"] ?? 0,
    http_req_duration_p99_ms: duration["p(99)"] ?? 0,
    http_req_failed_rate: failed.rate ?? 0,
  };
  return {
    "k6-summary.json": JSON.stringify(summary, null, 2),
  };
}
