import { summarizeSuite } from "./core/report.ts";

export interface CliIO {
  stdout: (line: string) => void;
  stderr: (line: string) => void;
}

export function runCli(args: string[], inputJson: string, io: CliIO): number {
  const jsonMode = args.includes("--json");
  let parsed: unknown;
  try {
    parsed = JSON.parse(inputJson);
  } catch (err) {
    io.stderr(`invalid JSON input: ${err instanceof Error ? err.message : String(err)}`);
    return 2;
  }

  try {
    const summary = summarizeSuite(parsed);
    if (jsonMode) {
      io.stdout(JSON.stringify(summary));
    } else {
      io.stdout(
        `total=${summary.total} passed=${summary.passed} failed=${summary.failed} skipped=${summary.skipped}`,
      );
    }
    return summary.ok ? 0 : 1;
  } catch (err) {
    io.stderr(`validation error: ${err instanceof Error ? err.message : String(err)}`);
    return 2;
  }
}
