import fs from "node:fs";
import { defineConfig, devices } from "@playwright/test";
import { getConfig } from "./config/env.js";

const config = getConfig();
const authFile = ".auth/user.json";
const willCreateAuthState = Boolean(config.authApiUrl && config.authUserEmail && config.authUserPassword);
const useAuthState = fs.existsSync(authFile) || willCreateAuthState;

export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  forbidOnly: config.ci,
  // Explicit default test timeout: a hanging spec fails in 30s instead of
  // stalling CI on the global runner default.
  timeout: 30_000,
  // Zero retries everywhere: a flaky test must fail the gate, never pass on a
  // retry (the "green twice" rule is --repeat-each=2, not retries).
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: config.baseUrl,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [
    {
      name: "setup",
      testMatch: /.*\.setup\.ts/,
    },
    {
      name: "chromium",
      dependencies: ["setup"],
      use: {
        ...devices["Desktop Chrome"],
        ...(useAuthState ? { storageState: authFile } : {}),
      },
    },
  ],
});
