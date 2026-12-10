import fs from "node:fs";
import path from "node:path";

// Lightweight OpenAPI path-coverage check (zero extra dependencies).
// Compares paths declared in openapi.json (or OPENAPI_SPEC) against route
// references in tests/ so new or renamed endpoints are caught early.
const specPath = process.argv[2] || process.env.OPENAPI_SPEC || "openapi.json";
const strict = process.env.OPENAPI_DRIFT_STRICT === "1";

if (!fs.existsSync(specPath)) {
  console.log(`openapi-drift: ${specPath} not found — skipping (pass a path or set OPENAPI_SPEC to enable).`);
  process.exit(0);
}

const raw = fs.readFileSync(specPath, "utf8");
const doc = JSON.parse(raw) as { paths?: Record<string, Record<string, unknown>> };
const specPaths = Object.keys(doc.paths ?? {});

const testsDir = path.resolve("tests");
let combinedTests = "";
if (fs.existsSync(testsDir)) {
  for (const entry of fs.readdirSync(testsDir, { recursive: true, withFileTypes: true })) {
    if (entry.isFile() && entry.name.endsWith(".ts")) {
      combinedTests += `${fs.readFileSync(path.join(entry.parentPath, entry.name), "utf8")}\n`;
    }
  }
}

const uncovered = specPaths.filter((route) => {
  // Normalize OpenAPI path params like /users/{id} to prefix /users/ for matching.
  const staticPrefix = route.split("{")[0];
  return !combinedTests.includes(route) && !combinedTests.includes(staticPrefix);
});

if (uncovered.length === 0) {
  console.log(`openapi-drift: all ${specPaths.length} OpenAPI path(s) referenced in tests/.`);
  process.exit(0);
}

console.log(`openapi-drift: ${uncovered.length}/${specPaths.length} OpenAPI path(s) have no matching test reference:`);
for (const route of uncovered) {
  console.log(`  - ${route}`);
}
if (strict) {
  process.exit(1);
}
