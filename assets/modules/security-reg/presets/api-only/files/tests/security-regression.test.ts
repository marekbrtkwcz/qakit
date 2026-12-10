import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";

const target = process.env.API_BASE_URL ?? "http://localhost:3000";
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

describe("Security regression baseline", { skip: skipWithoutAllowlist }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(target);
  });

  it("responses include baseline security headers", async () => {
    const res = await fetch(target);
    assert.equal(res.headers.get("x-content-type-options"), "nosniff");
  });
});

// BOLA / IDOR: another user's resource must not be reachable with this identity.
describe("BOLA (IDOR) baseline", { skip: bolaURL === "" }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(bolaURL);
  });

  it("cross-user resource access is denied", async () => {
    const res = await fetch(bolaURL, { headers: secHeaders });
    assert.ok(res.status >= 400, `expected 4xx/5xx for cross-user access, got ${res.status}`);
  });
});

// BFLA: a privileged function must not be invokable with this identity.
describe("BFLA baseline", { skip: bflaURL === "" }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(bflaURL);
  });

  it(`privileged function (${bflaMethod}) is denied`, async () => {
    const res = await fetch(bflaURL, {
      method: bflaMethod,
      headers: { ...secHeaders, "content-type": "application/json" },
    });
    assert.ok(res.status >= 400, `expected 4xx/5xx for privileged function call, got ${res.status}`);
  });
});

// Mass Assignment: elevated fields must be rejected or at least never reflected.
describe("Mass Assignment baseline", { skip: maURL === "" }, () => {
  beforeEach(() => {
    assertAllowlistedTarget(maURL);
  });

  it("elevated fields are rejected or not reflected", async () => {
    const res = await fetch(maURL, {
      method: "POST",
      headers: { ...secHeaders, "content-type": "application/json" },
      body: JSON.stringify(maFields),
    });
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
