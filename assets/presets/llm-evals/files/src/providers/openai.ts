import { z } from "zod";
import { postJson } from "./http.js";
import { ProviderError } from "./types.js";
import type { GenerateRequest, GenerateResult, Provider } from "./types.js";

/** Subset of the OpenAI chat-completions response qakit relies on. */
const ChatCompletionSchema = z.object({
  model: z.string().optional(),
  choices: z
    .array(
      z.object({
        message: z.object({ content: z.string().nullish() }),
      }),
    )
    .min(1),
  usage: z
    .object({
      prompt_tokens: z.number().optional(),
      completion_tokens: z.number().optional(),
    })
    .optional(),
});

export interface OpenAICompatibleConfig {
  model: string;
  /** Base URL without the /chat/completions suffix, e.g. https://api.openai.com/v1. */
  baseUrl: string;
  apiKey: string;
  temperature: number;
  timeoutMs: number;
  maxRetries: number;
  retryDelayMs?: number;
}

/**
 * OpenAI-compatible adapter: the same wire format is served by OpenAI, Mistral,
 * Azure OpenAI, Ollama, vLLM and llama.cpp, so one adapter covers them all — only
 * the base URL changes.
 */
export function createOpenAIProvider(config: OpenAICompatibleConfig): Provider {
  const baseUrl = config.baseUrl.replace(/\/+$/, "");
  const url = `${baseUrl}/chat/completions`;

  return {
    kind: "openai",
    label: `openai-compatible:${config.model} @ ${baseUrl}`,
    model: config.model,
    async generate(request: GenerateRequest): Promise<GenerateResult> {
      const startedAt = Date.now();
      const payload = await postJson({
        url,
        provider: "openai-compatible",
        headers: { authorization: `Bearer ${config.apiKey}` },
        body: {
          model: config.model,
          temperature: config.temperature,
          messages: request.messages,
        },
        timeoutMs: config.timeoutMs,
        maxRetries: config.maxRetries,
        retryDelayMs: config.retryDelayMs,
      });

      const parsed = ChatCompletionSchema.safeParse(payload);
      if (!parsed.success) {
        throw new ProviderError(`openai-compatible response did not match chat-completions: ${parsed.error.message}`);
      }

      return {
        text: parsed.data.choices[0]?.message.content ?? "",
        latencyMs: Date.now() - startedAt,
        model: parsed.data.model ?? config.model,
        usage: {
          inputTokens: parsed.data.usage?.prompt_tokens,
          outputTokens: parsed.data.usage?.completion_tokens,
        },
      };
    },
  };
}
