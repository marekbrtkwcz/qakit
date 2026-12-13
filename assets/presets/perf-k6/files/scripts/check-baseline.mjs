import fs from "node:fs";
import dotenv from "dotenv";

// Node-side only: reads K6_MAX_REGRESSION_RATIO from .env when present.
// Variables already set in the environment (CI) win over the file.
dotenv.config({ quiet: true });

// Deterministic CI baseline regression check for k6 handleSummary output.
// Compares k6-summary.json against k6-baseline.json (if present).
const summaryFile = process.argv[2] || "k6-summary.json";
const baselineFile = process.argv[3] || "k6-baseline.json";
const maxRegressionRatio = Number(process.env.K6_MAX_REGRESSION_RATIO || "0.20");

if (!fs.existsSync(baselineFile)) {
  console.log(`k6-baseline: ${baselineFile} not found — skipping regression comparison.`);
  process.exit(0);
}
if (!fs.existsSync(summaryFile)) {
  console.error(`k6-baseline: ${summaryFile} not found — run 'npm run smoke' first.`);
  process.exit(1);
}

const current = JSON.parse(fs.readFileSync(summaryFile, "utf8"));
const baseline = JSON.parse(fs.readFileSync(baselineFile, "utf8"));

const failures = [];
for (const key of ["http_req_duration_p95_ms", "http_req_duration_p99_ms"]) {
  const baseVal = Number(baseline[key] ?? 0);
  const currVal = Number(current[key] ?? 0);
  if (baseVal > 0 && currVal > baseVal * (1 + maxRegressionRatio)) {
    failures.push(`${key}: ${currVal.toFixed(1)}ms exceeds baseline ${baseVal.toFixed(1)}ms (+${Math.round(maxRegressionRatio * 100)}%)`);
  }
}
if (Number(current.http_req_failed_rate ?? 0) > Number(baseline.http_req_failed_rate ?? 0) + 0.005) {
  failures.push(`http_req_failed_rate regressed: ${current.http_req_failed_rate} vs baseline ${baseline.http_req_failed_rate}`);
}

if (failures.length > 0) {
  console.error("k6-baseline: performance regression detected:");
  for (const msg of failures) {
    console.error(`  - ${msg}`);
  }
  process.exit(1);
}
console.log("k6-baseline: metrics within allowed regression budget.");
