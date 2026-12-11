import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { describe, test } from "node:test";

// The shell hook (block-heavy-k6.sh) is only a helper and can be bypassed
// (e.g. `(k6 run --vus 500 x.ts)`). The authoritative limit lives in the
// scenario itself: every file in k6/scenarios/ must call
// assertAgentLoadLimits(exec.test.options, __ENV) in setup(), because that
// reads the FINAL resolved options and no shell encoding can bypass it.
const scenariosDir = new URL("../k6/scenarios/", import.meta.url);

describe("every k6 scenario enforces the kill switch in setup()", () => {
  const files = readdirSync(scenariosDir).filter((f) => f.endsWith(".ts"));

  test("k6/scenarios/ is not empty", () => {
    assert.ok(files.length > 0, "expected at least one scenario in k6/scenarios/");
  });

  for (const file of files) {
    test(`${file} calls assertAgentLoadLimits in setup()`, () => {
      const source = readFileSync(new URL(file, scenariosDir), "utf8");
      const setup = source.match(/export\s+(?:async\s+)?function\s+setup\s*\(/);
      assert.ok(setup, `${file}: must export setup()`);
      const body = source.slice(setup.index);
      assert.match(body, /assertAgentLoadLimits\s*\(\s*exec\.test\.options\s*,\s*__ENV\s*\)/, `${file}: setup() must call assertAgentLoadLimits(exec.test.options, __ENV)`);
    });
  }
});
