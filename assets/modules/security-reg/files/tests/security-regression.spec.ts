import assert from "node:assert/strict";
import { describe, it } from "node:test";

const targetUrl = process.env.BASE_URL ?? "http://localhost:3000";
const allowlist = (process.env.QAKIT_SEC_ALLOWLIST ?? "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

function assertAllowlistedTarget(url: string): void {
  if (!allowlist.some((allowed) => url.startsWith(allowed))) {
    throw new Error(
      `KILL SWITCH: Refusing to run security regression tests against non-allowlisted target "${url}". Set QAKIT_SEC_ALLOWLIST explicitly.`
    );
  }
}

export function redactSecret(value: string): string {
  if (value.length <= 8) return "***";
  return `${value.slice(0, 4)}...***`;
}

describe("Security Regression Baseline", () => {
  it("enforces target allowlist kill switch and baseline security headers", async () => {
    assertAllowlistedTarget(targetUrl);

    const res = await fetch(targetUrl);
    assert.ok(res.headers.get("x-content-type-options"), "expected X-Content-Type-Options header");
  });
});
