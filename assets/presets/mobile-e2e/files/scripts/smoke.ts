import { spawnSync } from "node:child_process";

// CI-safe smoke check: unit tests plus a Maestro dry run of every flow
// (validates flow YAML without needing a device). Never launches Appium.
const steps: Array<[string, string, string[]]> = [
  ["Unit tests", "node", ["--experimental-strip-types", "--test", "tests/unit/*.test.ts"]],
  ["Maestro flow dry-run", "maestro", ["test", "--dry-run", "flows/"]],
];

let failed = false;
for (const [label, cmd, args] of steps) {
  console.log(`\n=== ${label} ===`);
  const res = spawnSync(cmd, args, { stdio: "inherit", shell: process.platform === "win32" });
  if (res.status !== 0) {
    console.error(`${label} failed (exit ${res.status ?? "signal"})`);
    failed = true;
  }
}

if (failed) {
  process.exit(1);
}
console.log("\nSmoke check passed.");
