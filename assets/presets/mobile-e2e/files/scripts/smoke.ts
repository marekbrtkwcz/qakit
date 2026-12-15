import { spawnSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";

// CI-safe smoke check: unit tests plus deterministic structural validation of
// every Maestro flow YAML under flows/ (Maestro CLI has no device-free
// --dry-run flag). Never launches Appium or requires an emulator.
console.log("\n=== Unit tests ===");
const unitRes = spawnSync("node", ["--experimental-strip-types", "--test", "tests/unit/*.test.ts"], {
  stdio: "inherit",
  shell: process.platform === "win32",
});
if (unitRes.status !== 0) {
  console.error(`Unit tests failed (exit ${unitRes.status ?? "signal"})`);
  process.exit(1);
}

console.log("\n=== Maestro flow structural check ===");
const flowsDir = path.resolve("flows");
const flowFiles = readdirSync(flowsDir)
  .filter((name) => name.endsWith(".yaml") || name.endsWith(".yml"))
  .sort();

if (flowFiles.length === 0) {
  console.error("No Maestro flow YAML files found under flows/");
  process.exit(1);
}

let failed = false;
for (const file of flowFiles) {
  const full = path.join(flowsDir, file);
  const raw = readFileSync(full, "utf8");
  const hasAppId = /^\s*appId\s*:\s*\S+/m.test(raw);
  const hasSeparator = /^\s*---\s*$/m.test(raw);
  const hasSteps = /^\s*-\s+\S+/m.test(raw);
  if (!hasAppId || !hasSeparator || !hasSteps) {
    console.error(`Invalid Maestro flow ${file}: expected appId header, '---' separator, and at least one step`);
    failed = true;
    continue;
  }
  console.log(`  ok  flows/${file}`);
}

if (failed) {
  process.exit(1);
}
console.log("\nSmoke check passed.");
