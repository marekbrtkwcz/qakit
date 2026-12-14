import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { loadConfig, resetConfigForTests } from "../../config/env.ts";

describe("loadConfig", () => {
  it("applies Android defaults", () => {
    resetConfigForTests();
    const cfg = loadConfig({});
    assert.equal(cfg.appiumHost, "127.0.0.1");
    assert.equal(cfg.appiumPort, 4723);
    assert.equal(cfg.platformName, "Android");
    assert.equal(cfg.deviceName, "emulator-5554");
    assert.equal(cfg.ci, false);
  });

  it("honours explicit overrides", () => {
    const cfg = loadConfig({
      APPIUM_PORT: "4725",
      PLATFORM_NAME: "iOS",
      BUNDLE_ID: "com.example.app",
      CI: "true",
    });
    assert.equal(cfg.appiumPort, 4725);
    assert.equal(cfg.platformName, "iOS");
    assert.equal(cfg.bundleId, "com.example.app");
    assert.equal(cfg.ci, true);
  });
});
