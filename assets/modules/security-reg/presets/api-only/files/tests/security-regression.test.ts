import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";

const target = process.env.API_BASE_URL ?? "http://localhost:3000";
const allowlist = (process.env.QAKIT_SEC_ALLOWLIST ?? "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

// KILL SWITCH: never run security regression checks against a non-allowlisted target.
function assertAllowlistedTarget(url: string): void {
  if (!allowlist.some((allowed) => url.startsWith(allowed))) {
    throw new Error(
      `KILL SWITCH: refusing to run security regression tests against "${url}". Set QAKIT_SEC_ALLOWLIST explicitly.`
    );
  }
}

export function redactSecret(value: string): string {
  return value.length <= 8 ? "***" : `${value.slice(0, 4)}...***`;
}

describe("Security regression baseline", () => {
  beforeEach(() => {
    assertAllowlistedTarget(target);
  });

  it("responses include baseline security headers", async () => {
    const res = await fetch(target);
    assert.equal(res.headers.get("x-content-type-options"), "nosniff");
  });
});
