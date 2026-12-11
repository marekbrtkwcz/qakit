import assert from "node:assert/strict";
import { describe, test } from "node:test";
import {
  AGENT_MAX_DURATION_S,
  AGENT_MAX_ITERATIONS,
  AGENT_MAX_VUS,
  assertAgentLoadLimits,
  effectiveMaxVus,
  parseDurationS,
} from "../k6/profiles.ts";

// k6 2.x nests the effective load in options.scenarios (not top-level vus /
// stages), and CLI flags do not surface as K6_* env vars. These tests use the
// real resolved shape, e.g. k6 run --vus 3 resolves to:
//   { scenarios: { default: { executor: "constant-vus", vus: 3, duration: "1s" } } }
describe("assertAgentLoadLimits (authoritative kill switch, resolved options)", () => {
  test("allows the default smoke run", () => {
    assertAgentLoadLimits({}, {});
    assertAgentLoadLimits({ scenarios: { default: { executor: "constant-vus", vus: 1, duration: "10s" } } }, {});
  });

  test("blocks --vus 3 resolved into a scenario", () => {
    const resolved = { scenarios: { default: { executor: "constant-vus", vus: 3, duration: "1s" } } };
    assert.throws(() => assertAgentLoadLimits(resolved, {}), /KILL SWITCH/);
  });

  test("blocks --stage 2s:3 / K6_STAGES resolved into scenario stages", () => {
    const resolved = {
      scenarios: { default: { executor: "ramping-vus", startVUs: 0, stages: [{ duration: "2s", target: 3 }] } },
    };
    assert.throws(() => assertAgentLoadLimits(resolved, {}), /KILL SWITCH/);
  });

  test("blocks maxVUs / preAllocatedVUs / startVUs above the limit", () => {
    assert.throws(() => assertAgentLoadLimits({ scenarios: { s: { maxVUs: 500 } } }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ scenarios: { s: { preAllocatedVUs: 50 } } }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ scenarios: { s: { startVUs: 10 } } }, {}), /KILL SWITCH/);
  });

  test("blocks long durations and iteration counts even at 1 VU", () => {
    assert.throws(() => assertAgentLoadLimits({ scenarios: { default: { vus: 1, duration: "10h" } } }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ duration: "10h" }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ iterations: 999999 }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ scenarios: { s: { iterations: 5000 } } }, {}), /KILL SWITCH/);
  });

  test("stage durations add up: --stage 200s:1 --stage 200s:1 is 400s > 300s", () => {
    const resolved = { scenarios: { default: { stages: [{ duration: "200s", target: 1 }, { duration: "200s", target: 1 }] } } };
    assert.throws(() => assertAgentLoadLimits(resolved, {}), /duration 400s > 300s/);
    // Two short stages that sum under the limit stay allowed.
    assertAgentLoadLimits({ scenarios: { default: { stages: [{ duration: "100s", target: 1 }, { duration: "100s", target: 1 }] } } }, {});
  });

  test("the error names only the exceeded limits", () => {
    assert.throws(
      () => assertAgentLoadLimits({ scenarios: { default: { vus: 3, duration: "2s" } } }, {}),
      (err: unknown) => /vus 3 > 1/.test(String(err)) && !/duration \d/.test(String(err)),
    );
  });

  test("blocks an explicit K6_VUS env var above the limit", () => {
    assert.throws(() => assertAgentLoadLimits({ scenarios: { default: { vus: 1, duration: "10s" } } }, { K6_VUS: "3" }), /KILL SWITCH/);
  });

  test("QAKIT_HEAVY_OK=1 from the environment lifts all limits (human/CI opt-in)", () => {
    assertAgentLoadLimits({ scenarios: { default: { vus: 500, duration: "2h" } } }, { QAKIT_HEAVY_OK: "1" });
    assertAgentLoadLimits({ iterations: 10_000_000 }, { QAKIT_HEAVY_OK: "1" });
  });
});

describe("effectiveMaxVus / parseDurationS", () => {
  test("reads scenario fields, not just top-level vus", () => {
    assert.equal(effectiveMaxVus({}), 1);
    assert.equal(effectiveMaxVus({ vus: 5 }), 5);
    assert.equal(effectiveMaxVus({ scenarios: { a: { vus: 3 } } }), 3);
    assert.equal(
      effectiveMaxVus({ scenarios: { a: { vus: 1, stages: [{ target: 20 }, { target: 150 }] }, b: { maxVUs: 7 } } }),
      150,
    );
    assert.equal(AGENT_MAX_VUS, 1);
    assert.equal(AGENT_MAX_DURATION_S, 300);
    assert.equal(AGENT_MAX_ITERATIONS, 1000);
  });

  test("parses k6 duration strings", () => {
    assert.equal(parseDurationS("10s"), 10);
    assert.equal(parseDurationS("1m30s"), 90);
    assert.equal(parseDurationS("2h"), 7200);
    assert.equal(parseDurationS("500ms"), 0.5);
    assert.equal(parseDurationS(undefined), 0);
    assert.equal(parseDurationS("garbage"), 0);
  });
});
