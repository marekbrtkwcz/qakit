import assert from "node:assert/strict";
import { describe, test } from "node:test";
import { AGENT_MAX_VUS, assertAgentLoadLimits } from "../k6/profiles.ts";

// The kill switch must hold no matter how the heavy run was launched:
// k6 exposes `--vus` as K6_VUS, so `k6 run --vus 500 x.ts`,
// `npm run smoke -- --vus 500`, `yarn smoke --vus 500` and
// `$env:K6_VUS=500; npm run smoke` all arrive here identically.
describe("assertAgentLoadLimits (authoritative kill switch)", () => {
  test("allows the default smoke run (no K6_VUS set)", () => {
    assertAgentLoadLimits({});
    assertAgentLoadLimits({ PROFILE: "smoke" });
    assertAgentLoadLimits({ K6_VUS: "" });
  });

  test("allows K6_VUS within the agent limit", () => {
    assertAgentLoadLimits({ K6_VUS: String(AGENT_MAX_VUS) });
    assertAgentLoadLimits({ K6_VUS: "1" });
  });

  test("blocks K6_VUS above the agent limit", () => {
    assert.throws(() => assertAgentLoadLimits({ K6_VUS: "500" }), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ K6_VUS: "2" }), /KILL SWITCH/);
    assert.throws(() => assertAgentLoadLimits({ K6_VUS: "abc" }), /KILL SWITCH/);
  });

  test("QAKIT_HEAVY_OK=1 from the environment lifts the cap (human/CI opt-in)", () => {
    assertAgentLoadLimits({ K6_VUS: "500", QAKIT_HEAVY_OK: "1" });
  });
});
