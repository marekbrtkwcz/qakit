import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { beforeEach, describe, it } from "node:test";

// Env reads use || (not ??): GitHub Actions renders unset repository variables
// as empty strings, not undefined, and JSON.parse("") would throw.
const target = process.env.API_BASE_URL || "http://localhost:3000";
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

export function redactSecret(value: string): string {
  return value.length <= 8 ? "***" : `${value.slice(0, 4)}...***`;
}

const skipWithoutAllowlist = allowlistRaw === "" && !targetAllowed(target);
if (skipWithoutAllowlist) {
  console.warn(
    `Security regression tests skipped: target "${target}" is not the local default and QAKIT_SEC_ALLOWLIST is not set. Set QAKIT_SEC_ALLOWLIST explicitly to run security checks against this target.`
  );
}
for (const probe of [bolaURL, bflaURL, maURL]) {
  if (probe === "" && !skipWithoutAllowlist) {
    console.warn(
      "Security probe skipped: one of QAKIT_SEC_BOLA_URL / QAKIT_SEC_BFLA_URL / QAKIT_SEC_MA_URL is not set. Configure them to assert BOLA/IDOR, BFLA, and Mass Assignment baselines (qa-security-reg)."
    );
  }
}
if ((bolaURL !== "" || bflaURL !== "" || maURL !== "") && !skipWithoutAllowlist) {
  if (secToken === "") {
    console.warn(
      "Security probe skipped: QAKIT_SEC_TOKEN is not set. Probes are authenticated attacks; set the identity under test (qa-security-reg)."
    );
  }
  if (controlURL === "") {
    console.warn(
      "Security probe skipped: QAKIT_SEC_CONTROL_URL is not set. A reachable control endpoint proves denials are real authorization decisions (qa-security-reg)."
    );
  }
}

// probeReady returns "" when the probe preconditions hold, or the skip reason.
function probeReady(url: string): string | false {
  if (url === "") {
    return "probe URL not set";
  }
  if (secToken === "") {
    return "QAKIT_SEC_TOKEN not set";
  }
  if (controlURL === "") {
    return "QAKIT_SEC_CONTROL_URL not set";
  }
  return false;
}

const bolaReady = probeReady(bolaURL);
const bflaReady = probeReady(bflaURL);
const maReady = probeReady(maURL);

// Control attempt: the probe identity must reach the control endpoint. Without
// it, a 403/404 on the probe URL could just be a broken app or a rejected token.
async function assertControlReachable(probe: string): Promise<void> {
  const res = await fetch(controlURL, { redirect: "manual", headers: authHeaders });
  assert.ok(
    res.status >= 200 && res.status < 400,
    `${probe}: control request to QAKIT_SEC_CONTROL_URL returned ${res.status}; the probe would be inconclusive (token rejected or app broken) — fix the identity/endpoint before trusting the probe`
  );
}

// qakit-optin: env=QAKIT_SEC_ALLOWLIST reason="runs only against localhost or an allowlisted target"
describe("Security regression baseline", { skip: skipWithoutAllowlist }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(target);
  });

  it("responses include baseline security headers", async () => {
    const res = await fetch(target, { redirect: "manual" });
    assert.equal(res.headers.get("x-content-type-options"), "nosniff");
  });

  it("CORS does not reflect arbitrary Origin with credentials", async () => {
    const untrusted = "https://evil.example";
    const res = await fetch(target, { redirect: "manual", headers: { origin: untrusted } });
    const acao = res.headers.get("access-control-allow-origin") || "";
    const acac = (res.headers.get("access-control-allow-credentials") || "").toLowerCase();
    assert.ok(
      !(acac === "true" && (acao === untrusted || acao === "*")),
      `CORS reflects untrusted origin "${acao}" with Access-Control-Allow-Credentials: true`,
    );
  });
});

// Secret hygiene: deterministic scan ensuring no live keys are committed in tests/.
describe("Secret hygiene baseline", () => {
  it("test sources contain no committed live secret patterns", () => {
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
        assert.ok(!re.test(content), `Potential live secret matching ${re} found in ${filePath}`);
      }
    }
  });
});

// JWT hardening: alg:none / unsigned token must be rejected with 401.
// qakit-optin: env=QAKIT_SEC_JWT_URL reason="probe runs once configured"
describe("JWT alg:none baseline", { skip: jwtURL === "" ? "QAKIT_SEC_JWT_URL not set" : false }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(jwtURL);
  });

  it("rejects alg:none unsigned JWT with 401", async () => {
    const unsigned = `${Buffer.from('{"alg":"none","typ":"JWT"}').toString("base64url")}.${Buffer.from('{"sub":"admin","role":"admin"}').toString("base64url")}.`;
    const res = await fetch(jwtURL, { redirect: "manual", headers: { authorization: `Bearer ${unsigned}` } });
    assert.equal(res.status, 401, `JWT alg:none must return 401, got ${res.status}`);
  });
});

// SSRF baseline: cloud metadata / loopback targets must be rejected.
// qakit-optin: env=QAKIT_SEC_SSRF_URL reason="probe runs once configured"
describe("SSRF baseline", { skip: ssrfURL === "" ? "QAKIT_SEC_SSRF_URL not set" : false }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(ssrfURL);
  });

  it("blocks cloud metadata address", async () => {
    const res = await fetch(ssrfURL, {
      redirect: "manual",
      method: "POST",
      headers: { ...authHeaders, "content-type": "application/json" },
      body: JSON.stringify({ [ssrfParam]: "http://169.254.169.254/latest/meta-data/" }),
    });
    assert.ok(
      res.status === 400 || res.status === 403 || res.status === 422,
      `SSRF: expected 400/403/422 for metadata URL, got ${res.status}`,
    );
  });
});

// Rate Limiting baseline: burst requests must trigger 429 or expose RateLimit headers.
// qakit-optin: env=QAKIT_SEC_RATELIMIT_URL reason="probe runs once configured"
describe("Rate Limiting baseline", { skip: rateLimitURL === "" ? "QAKIT_SEC_RATELIMIT_URL not set" : false }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(rateLimitURL);
  });

  it("enforces rate limiting under burst traffic", async () => {
    let saw429 = false;
    let sawHeader = false;
    for (let i = 0; i < rateLimitBurst; i++) {
      const res = await fetch(rateLimitURL, { redirect: "manual", headers: authHeaders });
      if (res.status === 429) saw429 = true;
      if (res.headers.has("ratelimit-limit") || res.headers.has("x-ratelimit-limit") || res.headers.has("retry-after")) {
        sawHeader = true;
      }
      if (saw429) break;
    }
    assert.ok(saw429 || sawHeader, `Rate Limiting: no 429 or RateLimit-* header observed across ${rateLimitBurst} requests`);
  });
});

// BOLA / IDOR: another user's resource must not be reachable with this identity.
// qakit-optin: env=QAKIT_SEC_BOLA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
describe("BOLA (IDOR) baseline", { skip: bolaReady }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(bolaURL);
    assertAllowlistedTarget(controlURL);
  });

  it("control: the probe identity can reach the control endpoint", async () => {
    await assertControlReachable("BOLA");
  });

  it("cross-user resource access is denied", async () => {
    const res = await fetch(bolaURL, { redirect: "manual", headers: authHeaders });
    assert.ok(
      res.status === 403 || res.status === 404,
      `BOLA: expected 403 or 404 for cross-user access, got ${res.status} — 401 means the token was not applied, 5xx means the endpoint is broken`
    );
  });
});

// BFLA: a privileged function must not be invokable with this identity.
// qakit-optin: env=QAKIT_SEC_BFLA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
describe("BFLA baseline", { skip: bflaReady }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(bflaURL);
    assertAllowlistedTarget(controlURL);
  });

  it("control: the probe identity can reach the control endpoint", async () => {
    await assertControlReachable("BFLA");
  });

  it(`privileged function (${bflaMethod}) is denied`, async () => {
    const res = await fetch(bflaURL, {
      redirect: "manual",
      method: bflaMethod,
      headers: { ...authHeaders, "content-type": "application/json" },
    });
    assert.ok(
      res.status === 403 || res.status === 404,
      `BFLA: expected 403 or 404 for privileged function call, got ${res.status} — 401 means the token was not applied, 5xx means the endpoint is broken`
    );
  });
});

// Mass Assignment: elevated fields must be rejected or at least never reflected.
// qakit-optin: env=QAKIT_SEC_MA_URL,QAKIT_SEC_TOKEN,QAKIT_SEC_CONTROL_URL reason="probe runs once configured"
describe("Mass Assignment baseline", { skip: maReady }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(maURL);
    assertAllowlistedTarget(controlURL);
  });

  it("control: the probe identity can reach the control endpoint", async () => {
    await assertControlReachable("Mass Assignment");
  });

  it("elevated fields are rejected or not reflected", async () => {
    const res = await fetch(maURL, {
      redirect: "manual",
      method: "POST",
      headers: { ...authHeaders, "content-type": "application/json" },
      body: JSON.stringify(maFields),
    });
    assert.ok(
      res.status < 500,
      `Mass Assignment: got ${res.status}; a server error is not a security pass — fix the endpoint before trusting this baseline`
    );
    if (res.status < 400) {
      const body = await res.text();
      for (const [field, value] of Object.entries(maFields)) {
        const leaked = `"${field}":${JSON.stringify(value)}`;
        assert.ok(
          !body.includes(leaked),
          `response reflects elevated field ${leaked}; reject or strip it server-side`
        );
      }
    }
  });
});
