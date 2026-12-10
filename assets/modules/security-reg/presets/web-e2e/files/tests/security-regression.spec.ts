import { expect, test } from "@playwright/test";

// Env reads use || (not ??): GitHub Actions renders unset repository variables
// as empty strings, not undefined, and JSON.parse("") would throw.
const target = process.env.BASE_URL || "http://localhost:3000";
// Explicit allowlist wins. Without QAKIT_SEC_ALLOWLIST only the local default
// target is allowed; any other target skips the suite instead of attacking it.
const allowlistRaw = (process.env.QAKIT_SEC_ALLOWLIST || "").trim();
const allowlist = (allowlistRaw !== "" ? allowlistRaw : "http://localhost:3000")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

// Configurable security probes (BOLA/IDOR, BFLA, Mass Assignment). Each probe
// targets an explicit URL; an unset probe skips instead of guessing app internals.
const bolaURL = (process.env.QAKIT_SEC_BOLA_URL || "").trim();
const bflaURL = (process.env.QAKIT_SEC_BFLA_URL || "").trim();
const bflaMethod = (process.env.QAKIT_SEC_BFLA_METHOD || "POST").toUpperCase();
const maURL = (process.env.QAKIT_SEC_MA_URL || "").trim();
const maFields: Record<string, unknown> = JSON.parse(
  process.env.QAKIT_SEC_MA_FIELDS || '{"role":"admin","isAdmin":true}'
);
const secHeaders: Record<string, string> = JSON.parse(process.env.QAKIT_SEC_HEADERS || "{}");
// Probes are authenticated attacks: they need the identity under test
// (QAKIT_SEC_TOKEN, sent as Bearer) and a control URL that this identity can
// reach, so a denial on the probe URL is a real authorization decision and not
// a broken endpoint or a rejected token.
const secToken = (process.env.QAKIT_SEC_TOKEN || "").trim();
const controlURL = (process.env.QAKIT_SEC_CONTROL_URL || "").trim();

const authHeaders: Record<string, string> = { ...secHeaders };
if (secToken !== "" && !Object.keys(secHeaders).some((k) => k.toLowerCase() === "authorization")) {
  authHeaders.authorization = `Bearer ${secToken}`;
}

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

// probeReady returns false when the probe preconditions hold, or the skip reason.
function probeReady(url: string): string | false {
  if (url === "") {
    return "probe URL not set";
  }
  if (secToken === "") {
    return "QAKIT_SEC_TOKEN not set (probes are authenticated attacks)";
  }
  if (controlURL === "") {
    return "QAKIT_SEC_CONTROL_URL not set (a reachable control endpoint proves denials are real)";
  }
  return false;
}

const bolaReady = probeReady(bolaURL);
const bflaReady = probeReady(bflaURL);
const maReady = probeReady(maURL);

// Control attempt: the probe identity must reach the control endpoint. Without
// it, a 403/404 on the probe URL could just be a broken app or a rejected token.
async function assertControlReachable(request: import("@playwright/test").APIRequestContext, probe: string) {
  const res = await request.get(controlURL, { headers: authHeaders });
  expect(
    res.status(),
    `${probe}: control request to QAKIT_SEC_CONTROL_URL failed; the probe would be inconclusive (token rejected or app broken) — fix the identity/endpoint before trusting the probe`
  ).toBeLessThan(400);
}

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
  test.skip(!!bolaReady, `QAKIT_SEC_BOLA_URL probe skipped: ${bolaReady}`);

  test.beforeEach(() => {
    assertAllowlistedTarget(bolaURL);
    assertAllowlistedTarget(controlURL);
  });

  test("control: the probe identity can reach the control endpoint", async ({ request }) => {
    await assertControlReachable(request, "BOLA");
  });

  test("cross-user resource access is denied", async ({ request }) => {
    const res = await request.get(bolaURL, { headers: authHeaders });
    expect(
      res.status(),
      "BOLA: 401 means the token was not applied, 5xx means the endpoint is broken"
    ).toBeGreaterThanOrEqual(403);
    expect([403, 404], "BOLA: expected a real authorization denial").toContain(res.status());
  });
});

test.describe("BFLA baseline", () => {
  test.skip(!!bflaReady, `QAKIT_SEC_BFLA_URL probe skipped: ${bflaReady}`);

  test.beforeEach(() => {
    assertAllowlistedTarget(bflaURL);
    assertAllowlistedTarget(controlURL);
  });

  test("control: the probe identity can reach the control endpoint", async ({ request }) => {
    await assertControlReachable(request, "BFLA");
  });

  test(`privileged function (${bflaMethod}) is denied`, async ({ request }) => {
    const res = await request.fetch(bflaURL, {
      method: bflaMethod,
      headers: { ...authHeaders, "content-type": "application/json" },
    });
    expect(
      res.status(),
      "BFLA: 401 means the token was not applied, 5xx means the endpoint is broken"
    ).toBeGreaterThanOrEqual(403);
    expect([403, 404], "BFLA: expected a real authorization denial").toContain(res.status());
  });
});

test.describe("Mass Assignment baseline", () => {
  test.skip(!!maReady, `QAKIT_SEC_MA_URL probe skipped: ${maReady}`);

  test.beforeEach(() => {
    assertAllowlistedTarget(maURL);
    assertAllowlistedTarget(controlURL);
  });

  test("control: the probe identity can reach the control endpoint", async ({ request }) => {
    await assertControlReachable(request, "Mass Assignment");
  });

  test("elevated fields are rejected or not reflected", async ({ request }) => {
    const res = await request.post(maURL, {
      headers: { ...authHeaders, "content-type": "application/json" },
      data: maFields,
    });
    expect(
      res.status(),
      "Mass Assignment: a server error is not a security pass — fix the endpoint before trusting this baseline"
    ).toBeLessThan(500);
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
