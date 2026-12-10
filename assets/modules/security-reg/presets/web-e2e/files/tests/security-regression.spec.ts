import { expect, test } from "@playwright/test";

const target = process.env.BASE_URL ?? "http://localhost:3000";
// Explicit allowlist wins. Without QAKIT_SEC_ALLOWLIST only the local default
// target is allowed; any other target skips the suite instead of attacking it.
const allowlistRaw = (process.env.QAKIT_SEC_ALLOWLIST ?? "").trim();
const allowlist = (allowlistRaw !== "" ? allowlistRaw : "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

function parseOrigin(raw: string): string {
  const parsed = new URL(raw);
  if (parsed.protocol !== "http:" && parsed.protocol !== "https://") {
    throw new Error(`Unsupported protocol in "${raw}"`);
  }
  return parsed.origin;
}

function targetAllowed(url: string): boolean {
  try {
    const targetOrigin = parseOrigin(url);
    return new Set(allowlist.map(parseOrigin)).has(targetOrigin);
  } catch {
    return false;
  }
}

// KILL SWITCH: never run security regression checks against a non-allowlisted target origin.
function assertAllowlistedTarget(url: string): void {
  const targetOrigin = parseOrigin(url);
  if (!targetAllowed(url)) {
    throw new Error(
      `KILL SWITCH: refusing to run security regression tests against "${targetOrigin}". Add it to QAKIT_SEC_ALLOWLIST explicitly.`
    );
  }
}

const skipWithoutAllowlist = allowlistRaw === "" && !targetAllowed(target);

test.describe("Security regression baseline", () => {
  test.skip(
    skipWithoutAllowlist,
    `Security regression tests skipped: target "${target}" is not the local default and QAKIT_SEC_ALLOWLIST is not set. Set QAKIT_SEC_ALLOWLIST explicitly to run security checks against this target.`
  );

  test.beforeEach(() => {
    assertAllowlistedTarget(target);
  });

  test("responses include baseline security headers", async ({ request }) => {
    const res = await request.get("/");
    expect(res.headers()["x-content-type-options"]).toBe("nosniff");
  });
});
