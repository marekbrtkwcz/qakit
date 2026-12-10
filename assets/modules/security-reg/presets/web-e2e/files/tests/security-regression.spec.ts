import { expect, test } from "@playwright/test";

const target = process.env.BASE_URL ?? "http://localhost:3000";
// Explicit allowlist wins. Without QAKIT_SEC_ALLOWLIST only the local default
// target is allowed; any other target skips the suite instead of attacking it.
const allowlistRaw = (process.env.QAKIT_SEC_ALLOWLIST ?? "").trim();
const allowlist = (allowlistRaw !== "" ? allowlistRaw : "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

// Configurable security probes (BOLA/IDOR, BFLA, Mass Assignment). Each probe
// targets an explicit URL; an unset probe skips instead of guessing app internals.
const bolaURL = (process.env.QAKIT_SEC_BOLA_URL ?? "").trim();
const bflaURL = (process.env.QAKIT_SEC_BFLA_URL ?? "").trim();
const bflaMethod = (process.env.QAKIT_SEC_BFLA_METHOD ?? "POST").toUpperCase();
const maURL = (process.env.QAKIT_SEC_MA_URL ?? "").trim();
const maFields: Record<string, unknown> = JSON.parse(
  process.env.QAKIT_SEC_MA_FIELDS ?? '{"role":"admin","isAdmin":true}'
);
const secHeaders: Record<string, string> = JSON.parse(process.env.QAKIT_SEC_HEADERS ?? "{}");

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

test.describe("BOLA (IDOR) baseline", () => {
  test.skip(bolaURL === "", "QAKIT_SEC_BOLA_URL is not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(bolaURL);
  });

  test("cross-user resource access is denied", async ({ request }) => {
    const res = await request.get(bolaURL, { headers: secHeaders });
    expect(res.status()).toBeGreaterThanOrEqual(400);
  });
});

test.describe("BFLA baseline", () => {
  test.skip(bflaURL === "", "QAKIT_SEC_BFLA_URL is not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(bflaURL);
  });

  test(`privileged function (${bflaMethod}) is denied`, async ({ request }) => {
    const res = await request.fetch(bflaURL, {
      method: bflaMethod,
      headers: { ...secHeaders, "content-type": "application/json" },
    });
    expect(res.status()).toBeGreaterThanOrEqual(400);
  });
});

test.describe("Mass Assignment baseline", () => {
  test.skip(maURL === "", "QAKIT_SEC_MA_URL is not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(maURL);
  });

  test("elevated fields are rejected or not reflected", async ({ request }) => {
    const res = await request.post(maURL, {
      headers: { ...secHeaders, "content-type": "application/json" },
      data: maFields,
    });
    if (res.status() < 400) {
      const body = await res.text();
      for (const [field, value] of Object.entries(maFields)) {
        const leaked = `"${field}":${JSON.stringify(value)}`;
        expect(body, `response reflects elevated field ${leaked}; reject or strip it server-side`).not.toContain(
          leaked
        );
      }
    }
  });
});
