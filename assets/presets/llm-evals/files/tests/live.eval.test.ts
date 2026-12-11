import path from "node:path";
import { describe, expect, test } from "vitest";
import { loadConfig } from "../config/env.js";
import { resolveProvider } from "../src/providers/index.js";
import { runEvalSuite } from "../src/run.js";
import { thresholdsFromEnv } from "../src/scoring/thresholds.js";

// Opt-in only: `npm run eval:live` sets EVAL_LIVE=1 and runs this file, so a plain
// `npm test` stays offline and free. A real run needs EVAL_PROVIDER (+ EVAL_MODEL,
// EVAL_API_KEY) or EVAL_TARGET_URL; misconfiguration fails loudly instead of
// grading canned answers.
// scripts/eval-live.mjs has already loaded .env, so loadConfig() (no dotenv) is enough.
const config = loadConfig();

describe.skipIf(!config.live)("live LLM evaluation (real provider calls)", () => {
  test(
    "the configured provider clears the dataset thresholds and writes the report",
    async () => {
      const outcome = await runEvalSuite({
        datasetPath: path.resolve("datasets", "smoke.jsonl"),
        provider: resolveProvider(),
        thresholds: thresholdsFromEnv(),
        systemPrompt: config.systemPrompt || undefined,
        reportPaths: {
          json: config.reportPath,
          markdown: config.reportMarkdownPath,
        },
      });

      for (const line of outcome.consoleLines) {
        console.log(line);
      }

      expect(outcome.report.summary.cases).toBeGreaterThan(0);
      expect(outcome.report.run.provider).not.toContain("sk-");
      expect(outcome.written?.json).toBeTruthy();
      expect(outcome.report.verdict.failures).toEqual([]);
      expect(outcome.passed).toBe(true);
    },
    120_000,
  );
});
