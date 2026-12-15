import { rmSync } from "node:fs";

const TARGETS = ["output", "coverage", "test-results", "playwright-report"];

for (const dir of TARGETS) {
  rmSync(dir, { recursive: true, force: true });
  console.log(`🧹 Cleaned ${dir}`);
}
