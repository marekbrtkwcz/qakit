import { describe, expect, test } from "vitest";
import { runCli } from "../src/cli.ts";

describe("QA tooling CLI", () => {
  test("returns exit code 0 and JSON summary when all cases pass", () => {
    const out: string[] = [];
    const err: string[] = [];
    const payload = JSON.stringify([
      { name: "smoke", status: "passed", durationMs: 42 },
      { name: "boundary", status: "skipped", durationMs: 0 },
    ]);

    const code = runCli(["--json"], payload, {
      stdout: (line) => out.push(line),
      stderr: (line) => err.push(line),
    });

    expect(code).toBe(0);
    expect(err).toEqual([]);
    expect(JSON.parse(out[0] ?? "{}")).toMatchObject({ total: 2, passed: 1, failed: 0, skipped: 1, ok: true });
  });

  test("returns exit code 1 when any case failed", () => {
    const out: string[] = [];
    const payload = JSON.stringify([{ name: "login", status: "failed", durationMs: 120 }]);

    const code = runCli([], payload, {
      stdout: (line) => out.push(line),
      stderr: () => {},
    });

    expect(code).toBe(1);
    expect(out[0]).toContain("failed=1");
  });

  test("returns exit code 2 on malformed JSON or invalid schema", () => {
    const err: string[] = [];
    const code = runCli([], "{not-json", {
      stdout: () => {},
      stderr: (line) => err.push(line),
    });

    expect(code).toBe(2);
    expect(err[0]).toContain("invalid JSON");
  });
});
