import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { cancel, intro, isCancel, log, outro, select } from "@clack/prompts";

interface ScriptEntry {
  name: string;
  command: string;
}

interface ScriptCategory {
  id: "tests" | "quality" | "dependencies" | "other";
  title: string;
  scripts: ScriptEntry[];
}

interface PackageInfo {
  name: string;
  dir: string;
  scripts: ScriptEntry[];
}

const BACK_VALUE = "__back__";
const EXIT_VALUE = "__exit__";

const LIFECYCLE_HOOKS = new Set([
  "menu",
  "prepare",
  "preinstall",
  "postinstall",
  "prepublish",
  "prepublishOnly",
  "prepack",
  "postpack",
]);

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

function readPackageInfo(pkgPath: string): PackageInfo {
  const raw = fs.readFileSync(pkgPath, "utf8");
  const parsed: unknown = JSON.parse(raw);
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw new Error(`Invalid package.json at ${pkgPath}`);
  }

  const record = parsed as Record<string, unknown>;
  const name = typeof record.name === "string" && record.name.trim() !== "" ? record.name.trim() : path.basename(path.dirname(pkgPath));

  const scripts: ScriptEntry[] = [];
  if (typeof record.scripts === "object" && record.scripts !== null && !Array.isArray(record.scripts)) {
    for (const [scriptName, cmd] of Object.entries(record.scripts as Record<string, unknown>)) {
      if (typeof cmd === "string" && !LIFECYCLE_HOOKS.has(scriptName)) {
        scripts.push({ name: scriptName, command: cmd });
      }
    }
  }

  return {
    name,
    dir: path.dirname(pkgPath),
    scripts,
  };
}

function classifyScript(name: string): ScriptCategory["id"] {
  if (name.startsWith("deps:")) {
    return "dependencies";
  }
  if (
    name === "lint" ||
    name.startsWith("lint:") ||
    name === "format" ||
    name.startsWith("format:") ||
    name === "typecheck" ||
    name === "type-check" ||
    name === "build" ||
    name.startsWith("build:") ||
    name === "clean"
  ) {
    return "quality";
  }
  if (
    name === "test" ||
    name.startsWith("test:") ||
    name === "smoke" ||
    name.startsWith("eval:") ||
    name.startsWith("verify:") ||
    name.startsWith("openapi:") ||
    name.startsWith("baseline:") ||
    name === "e2e" ||
    name.startsWith("e2e:") ||
    name.endsWith(":test") ||
    name.endsWith(":check")
  ) {
    return "tests";
  }
  return "other";
}

function groupScripts(scripts: ScriptEntry[]): ScriptCategory[] {
  const buckets: Record<ScriptCategory["id"], ScriptEntry[]> = {
    tests: [],
    quality: [],
    dependencies: [],
    other: [],
  };

  for (const script of scripts) {
    buckets[classifyScript(script.name)].push(script);
  }

  const ordered: ScriptCategory[] = [
    { id: "tests", title: "🧪 Tests & Verification", scripts: buckets.tests },
    { id: "quality", title: "🧹 Code Quality & Build", scripts: buckets.quality },
    { id: "dependencies", title: "📦 Dependencies", scripts: buckets.dependencies },
    { id: "other", title: "⚙️ Other Scripts", scripts: buckets.other },
  ];

  return ordered.filter((category) => category.scripts.length > 0);
}

function printGroupedTasks(pkg: PackageInfo, categories: ScriptCategory[]): void {
  console.log(`${pkg.name} — available npm scripts:`);
  if (categories.length === 0) {
    console.log("  (no runnable scripts found in package.json)");
    return;
  }
  for (const category of categories) {
    console.log(`\n${category.title}:`);
    for (const entry of category.scripts) {
      console.log(`  - ${entry.name}: ${entry.command}`);
    }
  }
}

function printUsage(): void {
  console.log("Usage: npm run menu -- [--list | --run <script> | --help]");
}

interface RunResult {
  code: number;
  interrupted: boolean;
}

function runNpmScript(scriptName: string, cwd: string): Promise<RunResult> {
  return new Promise((resolve) => {
    let interrupted = false;
    const ignoreSigInt = (): void => {
      interrupted = true;
      return;
    };
    process.on("SIGINT", ignoreSigInt);

    const child =
      process.platform === "win32"
        ? spawn(process.env.ComSpec ?? "cmd.exe", ["/d", "/s", "/c", "npm", "run", scriptName], {
            cwd,
            stdio: "inherit",
          })
        : spawn("npm", ["run", scriptName], {
            cwd,
            stdio: "inherit",
          });

    const cleanup = (): void => {
      process.removeListener("SIGINT", ignoreSigInt);
    };

    child.on("error", (err) => {
      cleanup();
      console.error(`Failed to run "npm run ${scriptName}": ${err.message}`);
      resolve({ code: 1, interrupted });
    });

    child.on("close", (code, signal) => {
      cleanup();
      if (signal === "SIGINT" || interrupted) {
        resolve({ code: 130, interrupted: true });
        return;
      }
      resolve({ code: code ?? 1, interrupted: false });
    });
  });
}

type CliParseResult =
  | { mode: "help" }
  | { mode: "list" }
  | { mode: "run"; script: string }
  | { mode: "interactive" }
  | { mode: "error"; message: string };

function parseArgs(argv: string[]): CliParseResult {
  if (argv.length === 0) {
    return { mode: "interactive" };
  }
  const [arg, next, extra] = argv;
  if (arg === "--help" || arg === "-h") {
    return next ? { mode: "error", message: `Unexpected argument: ${next}` } : { mode: "help" };
  }
  if (arg === "--list") {
    return next ? { mode: "error", message: `Unexpected argument: ${next}` } : { mode: "list" };
  }
  if (arg === "--run") {
    if (!next || next.startsWith("-")) {
      return { mode: "error", message: "Missing script name after --run." };
    }
    if (extra) {
      return { mode: "error", message: `Unexpected argument: ${extra}` };
    }
    return { mode: "run", script: next };
  }
  if (arg.startsWith("--run=")) {
    const script = arg.slice("--run=".length);
    if (script === "") {
      return { mode: "error", message: "Missing script name after --run=." };
    }
    if (next) {
      return { mode: "error", message: `Unexpected argument: ${next}` };
    }
    return { mode: "run", script };
  }
  return { mode: "error", message: `Unknown option: ${arg}` };
}

async function runInteractiveMenu(pkg: PackageInfo, categories: ScriptCategory[]): Promise<number> {
  intro(`🚀 ${pkg.name} — Task Menu`);

  while (true) {
    const categoryOptions = [
      ...categories.map((cat) => ({
        value: cat.id as string,
        label: cat.title,
        hint: cat.scripts.map((s) => s.name).join(", "),
      })),
      { value: EXIT_VALUE, label: "👋 Exit" },
    ];

    const categoryChoice = await select({
      message: "🧭 Select a task category:",
      options: categoryOptions,
    });

    if (isCancel(categoryChoice) || categoryChoice === EXIT_VALUE) {
      if (isCancel(categoryChoice)) {
        cancel("👋 Cancelled.");
      } else {
        outro("👋 Done.");
      }
      return 0;
    }

    const selectedCategory = categories.find((cat) => cat.id === categoryChoice);
    if (!selectedCategory) {
      continue;
    }

    const taskOptions = [
      ...selectedCategory.scripts.map((s) => ({
        value: s.name,
        label: s.name,
        hint: s.command,
      })),
      { value: BACK_VALUE, label: "⬅️ Back to main menu" },
    ];

    const taskChoice = await select({
      message: `${selectedCategory.title} — choose a script:`,
      options: taskOptions,
    });

    if (isCancel(taskChoice) || taskChoice === BACK_VALUE) {
      continue;
    }

    let currentScript = taskChoice;
    while (true) {
      log.step(`▶️ Running: npm run ${currentScript}`);
      const result = await runNpmScript(currentScript, pkg.dir);

      if (result.interrupted) {
        log.info(`🛑 "${currentScript}" interrupted (Ctrl+C).`);
      } else if (result.code === 0) {
        log.success(`✅ "${currentScript}" finished with exit code 0.`);
      } else {
        log.warn(`⚠️ "${currentScript}" exited with code ${result.code}.`);
      }

      const nextAction = await select({
        message: "✨ What next?",
        options: [
          { value: "menu", label: "⬅️ Back to main menu" },
          { value: "rerun", label: `🔄 Run "${currentScript}" again` },
          { value: "exit", label: "👋 Exit" },
        ],
      });

      if (isCancel(nextAction) || nextAction === "menu") {
        break;
      }
      if (nextAction === "exit") {
        outro("👋 Done.");
        return 0;
      }
      currentScript = taskChoice;
    }
  }
}

async function main(): Promise<number> {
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

  const pkg = readPackageInfo(pkgPath);
  const categories = groupScripts(pkg.scripts);

  if (parsed.mode === "list") {
    printGroupedTasks(pkg, categories);
    return 0;
  }

  if (parsed.mode === "run") {
    const match = pkg.scripts.find((s) => s.name === parsed.script);
    if (!match) {
      const available = pkg.scripts.map((s) => s.name).join(", ");
      console.error(`Unknown or non-runnable script "${parsed.script}". Available: ${available || "(none)"}`);
      return 1;
    }
    const result = await runNpmScript(match.name, pkg.dir);
    return result.code;
  }

  if (pkg.scripts.length === 0) {
    console.log(`No runnable scripts found in ${pkgPath}.`);
    return 0;
  }

  if (!process.stdin.isTTY || !process.stdout.isTTY) {
    printGroupedTasks(pkg, categories);
    console.log("\nNon-interactive session detected. Use: npm run menu -- --run <script>");
    return 0;
  }

  return runInteractiveMenu(pkg, categories);
}

main()
  .then((code) => {
    process.exit(code);
  })
  .catch((err: unknown) => {
    const msg = err instanceof Error ? err.message : String(err);
    console.error(`menu: ${msg}`);
    process.exit(1);
  });
