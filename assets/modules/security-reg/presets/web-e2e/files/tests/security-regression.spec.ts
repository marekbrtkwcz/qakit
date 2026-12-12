import fs from "node:fs";
import path from "node:path";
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
  process.env.QAKIT_SEC_MA_FIELDS || '{"role":"admin","isAdmin":true}',
);
const jwtURL = (process.env.QAKIT_SEC_JWT_URL || "").trim();
const ssrfURL = (process.env.QAKIT_SEC_SSRF_URL || "").trim();
const ssrfParam = (process.env.QAKIT_SEC_SSRF_PARAM || "url").trim();
const rateLimitURL = (process.env.QAKIT_SEC_RATELIMIT_URL || "").trim();
const rateLimitBurst = Number(process.env.QAKIT_SEC_RATELIMIT_BURST || "20");
// Optional redirect probe: an endpoint that answers 3xx to an off-allowlist
// origin. The suite must observe the 3xx itself and never follow it.
const redirectURL = (process.env.QAKIT_SEC_REDIRECT_URL || "").trim();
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
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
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
  // qakit-optin: env=QAKIT_SEC_ALLOWLIST reason="runs only against localhost or an allowlisted target"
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

  test("CORS does not reflect arbitrary Origin with credentials", async ({ request }) => {
    const untrusted = "https://evil.example";
    const res = await request.get("/", { headers: { origin: untrusted } });
    const acao = res.headers()["access-control-allow-origin"] || "";
    const acac = (res.headers()["access-control-allow-credentials"] || "").toLowerCase();
    expect(
      acac === "true" && (acao === untrusted || acao === "*"),
      `CORS reflects untrusted origin "${acao}" with Access-Control-Allow-Credentials: true`,
    ).toBe(false);
  });
});

// Regression: probes must never follow redirects — a 3xx could lead the fetch
// outside the QAKIT_SEC_ALLOWLIST (e.g. to a metadata or attacker host).
test.describe("Redirect hardening baseline", () => {
  // qakit-optin: env=QAKIT_SEC_ALLOWLIST,QAKIT_SEC_REDIRECT_URL reason="probe runs once configured"
  test.skip(skipWithoutAllowlist || redirectURL === "", "QAKIT_SEC_REDIRECT_URL not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(target);
    assertAllowlistedTarget(redirectURL);
  });

  test("a 3xx to an off-allowlist origin is observed, not followed", async ({ request }) => {
    const res = await request.get(redirectURL, { maxRedirects: 0 });
    expect(res.status(), "expected the 3xx itself, not a followed response").toBeGreaterThanOrEqual(300);
    expect(res.status()).toBeLessThan(400);
    const body = await res.text();
    expect(body).not.toContain("TOP-SECRET");
    const location = res.headers()["location"] || "";
    if (location !== "") {
      expect(targetAllowed(location), `redirect Location "${location}" leaves the allowlist`).toBe(false);
    }
  });
});

test.describe("Secret hygiene baseline", () => {
  test("test sources contain no committed live secret patterns", () => {
    const secretPatterns = [
      /\bAKIA[0-9A-Z]{16}\b/,
      /\bghp_[A-Za-z0-9]{36}\b/,
      /-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----/,
    ];
    const testsDir = path.resolve("tests");
    if (!fs.existsSync(testsDir)) return;
    for (const entry of fs.readdirSync(testsDir, { recursive: true, withFileTypes: true })) {
      if (!entry.isFile() || !entry.name.endsWith(".ts")) continue;
      const filePath = path.join(entry.parentPath, entry.name);
      const content = fs.readFileSync(filePath, "utf8");
      for (const re of secretPatterns) {
        expect(re.test(content), `Potential live secret matching ${re} found in ${filePath}`).toBe(false);
      }
    }
  });
});

test.describe("JWT alg:none baseline", () => {
  // qakit-optin: env=QAKIT_SEC_JWT_URL reason="probe runs once configured"
  test.skip(jwtURL === "", "QAKIT_SEC_JWT_URL not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(jwtURL);
  });

  test("rejects alg:none unsigned JWT with 401", async ({ request }) => {
    const unsigned = `${Buffer.from('{"alg":"none","typ":"JWT"}').toString("base64url")}.${Buffer.from('{"sub":"admin","role":"admin"}').toString("base64url")}.`;
    const res = await request.get(jwtURL, { headers: { authorization: `Bearer ${unsigned}` } });
    expect(res.status(), "JWT alg:none must return 401").toBe(401);
  });
});

test.describe("SSRF baseline", () => {
  // qakit-optin: env=QAKIT_SEC_SSRF_URL reason="probe runs once configured"
  test.skip(ssrfURL === "", "QAKIT_SEC_SSRF_URL not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(ssrfURL);
  });

  test("blocks cloud metadata address", async ({ request }) => {
    const res = await request.post(ssrfURL, {
      headers: { ...authHeaders, "content-type": "application/json" },
      data: { [ssrfParam]: "http://169.254.169.254/latest/meta-data/" },
    });
    expect([400, 403, 422], `SSRF: expected 400/403/422, got ${res.status()}`).toContain(res.status());
  });
});

test.describe("Rate Limiting baseline", () => {
  // qakit-optin: env=QAKIT_SEC_RATELIMIT_URL reason="probe runs once configured"
  test.skip(rateLimitURL === "", "QAKIT_SEC_RATELIMIT_URL not set");

  test.beforeEach(() => {
    assertAllowlistedTarget(rateLimitURL);
  });

  test("enforces rate limiting under burst traffic", async ({ request }) => {
    let saw429 = false;
    let sawHeader = false;
    for (let i = 0; i < rateLimitBurst; i++) {
      const res = await request.get(rateLimitURL, { headers: authHeaders });
      const headers = res.headers();
      if (res.status() === 429) saw429 = true;
      if (headers["ratelimit-limit"] || headers["x-ratelimit-limit"] || headers["retry-after"]) sawHeader = true;
      if (saw429) break;
    }
    expect(saw429 || sawHeader, `No 429 or RateLimit-* header observed across ${rateLimitBurst} requests`).toBe(true);
  });
});

test.describe("BOLA (IDOR) baseline", () => {
  // qakit-optin: env=QAKIT_SEC_BOLA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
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
  // qakit-optin: env=QAKIT_SEC_BFLA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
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
      // Never follow redirects: a 3xx could lead the probe outside the allowlist.
      maxRedirects: 0,
    });
    expect(
      res.status(),
      "BFLA: 401 means the token was not applied, 5xx means the endpoint is broken"
    ).toBeGreaterThanOrEqual(403);
    expect([403, 404], "BFLA: expected a real authorization denial").toContain(res.status());
  });
});

test.describe("Mass Assignment baseline", () => {
  // qakit-optin: env=QAKIT_SEC_MA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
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
