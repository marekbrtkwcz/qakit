#!/usr/bin/env node
// Executable entry point: reads a JSON test report from stdin and prints the
// summary (human-readable, or JSON with --json). Wired via package.json "bin".
import { runCli } from "./cli.ts";

function readStdin(): Promise<string> {
  return new Promise((resolve, reject) => {
    let data = "";
    process.stdin.setEncoding("utf8");
    process.stdin.on("data", (chunk) => {
      data += chunk;
    });
    process.stdin.on("end", () => resolve(data));
    process.stdin.on("error", reject);
  });
}

const input = await readStdin();
const code = runCli(process.argv.slice(2), input, {
  stdout: (line) => process.stdout.write(`${line}\n`),
  stderr: (line) => process.stderr.write(`${line}\n`),
});
process.exit(code);
