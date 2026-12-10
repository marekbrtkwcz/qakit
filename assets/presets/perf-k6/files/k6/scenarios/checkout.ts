import http from "k6/http";
import { check, sleep } from "k6";
import { SharedArray } from "k6/data";
import type { Options } from "k6/options";
import { selectProfile } from "../profiles.ts";

interface TestUser {
  id: string;
  role: string;
}

const users = new SharedArray<TestUser>("users", () => JSON.parse(open("../data/users.json")) as TestUser[]);

const profile = selectProfile(__ENV.PROFILE || "smoke");

export const options: Options = {
  ...profile,
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500"],
  },
};

export default function (): void {
  const baseUrl = __ENV.BASE_URL || "http://localhost:3000";
  const user = users[__VU % users.length];

  const res = http.get(`${baseUrl}/api/users/${user.id}`, {
    tags: { name: "GET /api/users/:id" },
  });

  check(res, {
    "status is 200": (r) => r.status === 200,
  });

  sleep(1);
}
