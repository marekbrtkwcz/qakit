import fs from "node:fs";
import path from "node:path";

const TARGET_PATHS = [
  "playwright-report",
  "test-results",
  "blob-report",
  "playwright/.cache",
  ".auth",
  "playwright/.auth",
  "coverage",
  "dist",
  "pacts",
  "logs",
  ".qakit",
  ".stryker-tmp",
  "reports/mutation",
  "eval-report.json",
  "eval-report.md",
  "k6-summary.json",
  "junit.xml",
  "test-results.xml",
  "wdio-report",
  "wdio-logs",
  "maestro-report",
  "screenshots",
] as const;

const TARGET_EXTENSIONS = [".sarif", ".har"] as const;

type CliParseResult =
  | { mode: "help" }
  | { mode: "clean"; dryRun: boolean }
  | { mode: "error"; message: string };

function findPackageJson(startDir: string): string | null {
  let current = path.resolve(startDir);
  while (true) {
    const candidate = path.join(current, "package.json");
    if (fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
      return candidate;
    }
    const parent = path.dirname(current);
    if (parent === current) {
      return null;
    }
    current = parent;
  }
}

function parseArgs(argv: string[]): CliParseResult {
  if (argv.length === 0) {
    return { mode: "clean", dryRun: false };
  }
  const [arg, extra] = argv;
  if (arg === "--help" || arg === "-h") {
    return extra ? { mode: "error", message: `Unexpected argument: ${extra}` } : { mode: "help" };
  }
  if (arg === "--dry-run" || arg === "-n") {
    return extra ? { mode: "error", message: `Unexpected argument: ${extra}` } : { mode: "clean", dryRun: true };
  }
  return { mode: "error", message: `Unknown option: ${arg}` };
}

function printUsage(): void {
  console.log("Usage: npm run clean -- [--dry-run | --help]");
}

function isInsideProject(projectDir: string, fullPath: string): boolean {
  const prefix = projectDir.endsWith(path.sep) ? projectDir : `${projectDir}${path.sep}`;
  return fullPath.startsWith(prefix);
}

function collectArtifacts(projectDir: string): string[] {
  const found = new Set<string>();

  for (const rel of TARGET_PATHS) {
    const fullPath = path.resolve(projectDir, rel);
    if (isInsideProject(projectDir, fullPath) && fs.existsSync(fullPath)) {
      found.add(rel);
    }
  }

  for (const entry of fs.readdirSync(projectDir, { withFileTypes: true })) {
    if (!entry.isFile()) {
      continue;
    }
    if (TARGET_EXTENSIONS.some((ext) => entry.name.endsWith(ext))) {
      found.add(entry.name);
    }
  }

  return Array.from(found).sort((a, b) => a.localeCompare(b));
}

function main(): number {
  const parsed = parseArgs(process.argv.slice(2));
  if (parsed.mode === "help") {
    printUsage();
    return 0;
  }
  if (parsed.mode === "error") {
    console.error(parsed.message);
    printUsage();
    return 1;
  }

  const pkgPath = findPackageJson(process.cwd());
  if (!pkgPath) {
    console.error("Could not find package.json from current working directory.");
    return 1;
  }

  const projectDir = path.dirname(pkgPath);
  const targets = collectArtifacts(projectDir);

  if (targets.length === 0) {
    console.log("✨ Already clean — no test or report artifacts found.");
    return 0;
  }

  if (parsed.dryRun) {
    console.log(`🧹 Dry run — would remove ${targets.length} item(s):`);
    for (const rel of targets) {
      console.log(`  - ${rel}`);
    }
    return 0;
  }

  console.log("🧹 Cleaning test and report artifacts...");
  for (const rel of targets) {
    const fullPath = path.resolve(projectDir, rel);
    if (!isInsideProject(projectDir, fullPath)) {
      continue;
    }
    fs.rmSync(fullPath, { recursive: true, force: true });
    console.log(`  🗑️ Removed ${rel}`);
  }
  console.log(`✅ Cleaned ${targets.length} item(s).`);
  return 0;
}

process.exit(main());
