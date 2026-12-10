import fs from "node:fs";
import { defineConfig, devices } from "@playwright/test";

const authFile = ".auth/user.json";
const willCreateAuthState = Boolean(
  process.env.AUTH_API_URL && process.env.AUTH_USER_EMAIL && process.env.AUTH_USER_PASSWORD,
);
const useAuthState = fs.existsSync(authFile) || willCreateAuthState;

export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // Zero retries everywhere: a flaky test must fail the gate, never pass on a
  // retry (the "green twice" rule is --repeat-each=2, not retries).
  retries: 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: process.env.BASE_URL ?? "http://localhost:3000",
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
