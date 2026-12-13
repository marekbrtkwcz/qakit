import { spawnSync } from "node:child_process";
import fs from "node:fs";
import { withDotenv } from "./dotenv.ts";

// k6 does not read .env files, so this Node wrapper does it for `npm run smoke`.
// Extra arguments still reach k6, where the in-script kill switch checks them.
const dotenvSource = fs.existsSync(".env") ? fs.readFileSync(".env", "utf8") : "";
const args = ["run", "-e", "PROFILE=smoke", ...process.argv.slice(2), "k6/scenarios/checkout.ts"];
const result = spawnSync("k6", args, { stdio: "inherit", env: withDotenv(process.env, dotenvSource) });

if (result.error) {
  console.error(`smoke: could not start k6 (${result.error.message}); is k6 installed and on PATH?`);
}
process.exit(result.status ?? 1);
