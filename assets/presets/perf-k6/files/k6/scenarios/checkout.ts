import { check, sleep } from "k6";
import { SharedArray } from "k6/data";
import exec from "k6/execution";
import http from "k6/http";
import type { Options } from "k6/options";
import { loadConfig } from "../../config/env.ts";
import { assertAgentLoadLimits, selectProfile } from "../profiles.ts";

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

const config = loadConfig(__ENV);
const profileName = config.profile;
const profile = selectProfile(profileName);

export const options: Options = {
  ...profile,
  // p(99) is not in k6's default trend stats; without it the baseline export
  // below would always read 0 and the p99 regression check would be dead.
  summaryTrendStats: ["avg", "min", "med", "max", "p(90)", "p(95)", "p(99)"],
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500", "p(99)<1000"],
    checks: ["rate==1.0"],
  },
};

// Seed shared fixtures once before VUs start (never inside the hot VU loop).
export function setup(): SetupData {
  // Authoritative kill switch: reads the FINAL resolved options (CLI flags
  // like --vus/--stage included), so no shell encoding can bypass it.
  assertAgentLoadLimits(exec.test.options, __ENV);
  return {
    baseUrl: config.baseUrl,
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
    // k6 prints the "stdout" entry to the console; without it the run shows no
    // results on screen and only the JSON file is written.
    stdout: `${[
      `k6 summary (profile=${summary.profile})`,
      `  http_req_duration p95: ${Number(summary.http_req_duration_p95_ms).toFixed(1)} ms`,
      `  http_req_duration p99: ${Number(summary.http_req_duration_p99_ms).toFixed(1)} ms`,
      `  http_req_failed rate:  ${Number(summary.http_req_failed_rate).toFixed(4)}`,
    ].join("\n")}\n`,
    "k6-summary.json": JSON.stringify(summary, null, 2),
  };
}
