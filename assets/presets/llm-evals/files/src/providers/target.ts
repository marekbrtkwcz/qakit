import { z } from "zod";
import { postJson } from "./http.js";
import type { GenerateRequest, GenerateResult, Provider } from "./types.js";

/** Legacy system-under-test contract: POST {id, input} -> {text}. */
const TargetResponseSchema = z.object({ text: z.string() });

export interface TargetConfig {
  /** Absolute URL of the system under test. */
  url: string;
  timeoutMs: number;
  maxRetries: number;
  retryDelayMs?: number;
}

/**
 * Adapter for a bespoke system under test (your own RAG/agent endpoint). It keeps
 * the original qakit contract — POST {id, input} and read {text} — so an existing
 * harness keeps working while the report and thresholds get real.
 */
export function createTargetProvider(config: TargetConfig): Provider {
  const url = config.url.trim();

  return {
    kind: "target",
    label: `target @ ${url}`,
    model: "custom-target",
    async generate(request: GenerateRequest): Promise<GenerateResult> {
      const input = request.messages.filter((message) => message.role === "user").at(-1)?.content ?? "";
      const startedAt = Date.now();
      const payload = await postJson({
        url,
        provider: "target",
        headers: {},
        body: { id: request.caseId ?? "", input },
        timeoutMs: config.timeoutMs,
        maxRetries: config.maxRetries,
        retryDelayMs: config.retryDelayMs,
      });

      const parsed = TargetResponseSchema.safeParse(payload);
      return {
        text: parsed.success ? parsed.data.text : "",
        latencyMs: Date.now() - startedAt,
        model: "custom-target",
      };
    },
  };
}
