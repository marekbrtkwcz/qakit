import { resolveProvider } from "../providers/index.js";
import type { EvalCase, EvalOutput } from "./deterministic.js";

/**
 * Live runner used only when EVAL_LIVE=1 is set explicitly. It delegates to the
 * provider resolved from the environment (EVAL_PROVIDER: openai-compatible,
 * anthropic, or the custom EVAL_TARGET_URL system under test), so graded answers
 * are real and never hardcoded. It lives outside the test file so test modules
 * stay free of exports (biome noExportsInTest).
 */
export async function runTargetLive(evalCase: Pick<EvalCase, "id" | "input">): Promise<EvalOutput> {
  const provider = resolveProvider();
  const result = await provider.generate({
    messages: [{ role: "user", content: evalCase.input }],
    caseId: evalCase.id,
  });
  return { text: result.text, latencyMs: result.latencyMs };
}
