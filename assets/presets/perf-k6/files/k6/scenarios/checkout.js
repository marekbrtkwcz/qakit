import http from "k6/http";
import { check, sleep } from "k6";
import { SharedArray } from "k6/data";
import { selectProfile } from "../profiles.js";

const users = new SharedArray("users", () => JSON.parse(open("../data/users.json")));

const profile = selectProfile(__ENV.PROFILE || "smoke");

export const options = {
  ...profile,
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500"],
  },
};

export default function () {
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
