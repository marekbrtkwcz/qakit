import { spawnSync } from "node:child_process";
import * as p from "@clack/prompts";

const ACTIONS = [
  { value: "test", label: "🧪 Run offline fixture tests", hint: "npm test" },
  { value: "lint", label: "✨ Lint code (Biome)", hint: "npm run lint" },
  { value: "typecheck", label: "🔎 Typecheck (tsc)", hint: "npm run typecheck" },
  { value: "scrape", label: "🕸️  Run scraper (TARGET_URL)", hint: "npm run scrape" },
  { value: "clean", label: "🧹 Clean output & reports", hint: "npm run clean" },
  { value: "exit", label: "👋 Exit" },
] as const;

async function main(): Promise<void> {
  p.intro("🕸️  web-scraping — Task Menu");
  while (true) {
    const choice = await p.select({
      message: "Choose a task",
      options: [...ACTIONS],
    });
    if (p.isCancel(choice) || choice === "exit") {
      p.outro("Done!");
      break;
    }
    const npmBin = process.platform === "win32" ? "npm.cmd" : "npm";
    const args = choice === "test" ? ["test"] : ["run", choice];
    spawnSync(npmBin, args, { stdio: "inherit" });
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
