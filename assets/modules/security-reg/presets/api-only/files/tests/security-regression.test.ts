import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";

const target = process.env.API_BASE_URL ?? "http://localhost:3000";
const allowlist = (process.env.QAKIT_SEC_ALLOWLIST ?? "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

function parseOrigin(raw: string): string {
  const parsed = new URL(raw);
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    throw new Error(`Unsupported protocol in "${raw}"`);
  }
  return parsed.origin;
}

// KILL SWITCH: never run security regression checks against a non-allowlisted target origin.
function assertAllowlistedTarget(url: string): void {
  const targetOrigin = parseOrigin(url);
  const allowedOrigins = new Set(allowlist.map(parseOrigin));
  if (!allowedOrigins.has(targetOrigin)) {
    throw new Error(
      `KILL SWITCH: refusing to run security regression tests against "${targetOrigin}". Set QAKIT_SEC_ALLOWLIST explicitly.`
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
