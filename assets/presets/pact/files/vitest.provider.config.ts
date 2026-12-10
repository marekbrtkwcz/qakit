import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    environment: "node",
    include: ["tests/provider/**/*.verify.test.ts"],
    testTimeout: 30_000,
  },
});
