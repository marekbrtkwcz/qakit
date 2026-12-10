import { spawn } from "node:child_process";
import fs from "node:fs";
import { describe, expect, test } from "vitest";

interface RunResult {
  code: number | null;
  stdout: string;
  stderr: string;
}

// Runs the bin entry point as a real child process and feeds the report through
// stdin. execFile cannot pipe input, only spawn can.
function runBin(args: string[], input: string): Promise<RunResult> {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, ["src/bin.ts", ...args], {
      stdio: ["pipe", "pipe", "pipe"],
    });
    const stdout = child.stdout;
    const stderr = child.stderr;
    const stdin = child.stdin;
    if (!stdout || !stderr || !stdin) {
      reject(new Error("bin test harness requires piped stdio"));
      return;
    }

    let out = "";
    let err = "";
    stdout.setEncoding("utf8").on("data", (chunk: string) => {
      out += chunk;
    });
    stderr.setEncoding("utf8").on("data", (chunk: string) => {
      err += chunk;
    });
    child.on("error", reject);
    child.on("close", (code) => resolve({ code, stdout: out, stderr: err }));
    stdin.end(input);
  });
}

// Native TypeScript execution (node src/bin.ts) needs Node 23.6+.
const hasNativeTypeScript = Number(process.versions.node.split(".")[0]) >= 23;

// Regression tests for the CLI entry point: the package must expose a runnable
// bin (package.json "bin" -> src/bin.ts) that reads a JSON report from stdin.
describe("qa-tooling bin entry point", () => {
  test("package.json exposes src/bin.ts as a bin", () => {
    const pkg = JSON.parse(fs.readFileSync("package.json", "utf8")) as { bin?: Record<string, string> };
    expect(Object.values(pkg.bin ?? {})).toContain("src/bin.ts");
  });

  test("node src/bin.ts summarizes a passing report from stdin", async () => {
    if (!hasNativeTypeScript) {
      return;
    }
    const payload = JSON.stringify([{ name: "smoke", status: "passed", durationMs: 7 }]);
    const { code, stdout } = await runBin([], payload);
    expect(code).toBe(0);
    expect(stdout).toContain("total=1 passed=1");
  });

  test("node src/bin.ts --json prints a JSON summary with ok=true", async () => {
    if (!hasNativeTypeScript) {
      return;
    }
    const payload = JSON.stringify([{ name: "smoke", status: "passed", durationMs: 7 }]);
    const { stdout } = await runBin(["--json"], payload);
    expect(JSON.parse(stdout)).toMatchObject({ total: 1, passed: 1, failed: 0, ok: true });
  });

  test("node src/bin.ts exits 1 when a case failed", async () => {
    if (!hasNativeTypeScript) {
      return;
    }
    const payload = JSON.stringify([{ name: "login", status: "failed", durationMs: 120 }]);
    const { code } = await runBin([], payload);
    expect(code).toBe(1);
  });
});
