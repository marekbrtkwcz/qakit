import assert from "node:assert/strict";
import { describe, test } from "node:test";
import { AGENT_MAX_VUS, assertAgentLoadLimits, effectiveMaxVus } from "../k6/profiles.ts";

// The kill switch reads the FINAL resolved k6 options (exec.test.options):
// CLI flags do not surface as K6_* env vars, so `--vus 3`, `--stage 2s:3` and
// `K6_STAGES=2s:3` are caught via the resolved options, and an explicit
// `K6_VUS=3` env var is caught as well.
describe("assertAgentLoadLimits (authoritative kill switch)", () => {
  test("allows the default smoke run (vus=1, no stages)", () => {
    assertAgentLoadLimits({}, {});
    assertAgentLoadLimits({ vus: 1 }, { PROFILE: "smoke" });
    assertAgentLoadLimits({ vus: 1, stages: [{ duration: "10s", target: 1 }] }, {});
  });

  test("blocks resolved --vus above the agent limit", () => {
    assert.throws(() => assertAgentLoadLimits({ vus: 3 }, {}), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ vus: 500 }, {}), /KILL SWITCH/);
  });

  test("blocks resolved --stage / K6_STAGES targets above the limit", () => {
    assert.throws(() => assertAgentLoadLimits({ stages: [{ duration: "2s", target: 3 }] }, {}), /KILL SWITCH/);
    assert.throws(
      () => assertAgentLoadLimits({ stages: [{ duration: "1m", target: 20 }, { duration: "1m", target: 500 }] }, {}),
      /KILL SWITCH/,
    );
  });

  test("blocks an explicit K6_VUS env var above the limit", () => {
    assert.throws(() => assertAgentLoadLimits({ vus: 1 }, { K6_VUS: "3" }), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({}, { K6_VUS: "500" }), /KILL SWITCH/);
  });

  test("QAKIT_HEAVY_OK=1 from the environment lifts the cap (human/CI opt-in)", () => {
    assertAgentLoadLimits({ vus: 500, stages: [{ duration: "2s", target: 500 }] }, { QAKIT_HEAVY_OK: "1" });
    assertAgentLoadLimits({ vus: 1 }, { K6_VUS: "500", QAKIT_HEAVY_OK: "1" });
  });
});

describe("effectiveMaxVus", () => {
  test("peaks at the highest stage target when stages are set", () => {
    assert.equal(effectiveMaxVus({}), 1);
    assert.equal(effectiveMaxVus({ vus: 5 }), 5);
    assert.equal(effectiveMaxVus({ vus: 1, stages: [{ target: 20 }, { target: 150 }] }), 150);
    assert.equal(AGENT_MAX_VUS, 1);
  });
});
