#!/usr/bin/env node
// Runs the live LLM evaluation suite: real provider calls, quality thresholds and
// the JSON/Markdown report. A plain .mjs wrapper so the script needs no cross-env
// dependency, and it launches vitest through node itself instead of shelling out
// to npx (which fails with EINVAL on Windows spawnSync).
import { spawnSync } from "node:child_process";
import path from "node:path";
import dotenv from "dotenv";

// Only the opt-in live run reads .env; `npm test` stays offline and key-free.
// Variables already set in the environment (CI) win over the file.
dotenv.config({ quiet: true });

const vitestEntry = path.resolve("node_modules", "vitest", "vitest.mjs");
const result = spawnSync(process.execPath, [vitestEntry, "run", "tests/live.eval.test.ts"], {
  stdio: "inherit",
  env: { ...process.env, EVAL_LIVE: "1" },
});

if (result.error) {
  process.stderr.write(`eval:live could not start vitest (${vitestEntry}): ${result.error.message}\n`);
  process.exit(1);
}

process.exit(result.status ?? 1);
