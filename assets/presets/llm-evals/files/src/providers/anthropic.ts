import { z } from "zod";
import { postJson } from "./http.js";
import { ProviderError } from "./types.js";
import type { ChatMessage, GenerateRequest, GenerateResult, Provider } from "./types.js";

/** Subset of the Anthropic messages response qakit relies on. */
const MessagesSchema = z.object({
  model: z.string().optional(),
  content: z.array(z.object({ type: z.string(), text: z.string().optional() })),
  usage: z
    .object({
      input_tokens: z.number().optional(),
      output_tokens: z.number().optional(),
    })
    .optional(),
});

export interface AnthropicConfig {
  model: string;
  /** Base URL without the /messages suffix, e.g. https://api.anthropic.com/v1. */
  baseUrl: string;
  apiKey: string;
  /** Sent only when set: current Claude models reject an explicit temperature (400). */
  temperature?: number;
  maxTokens: number;
  timeoutMs: number;
  maxRetries: number;
  retryDelayMs?: number;
}

/**
 * Anthropic messages adapter. Unlike OpenAI, the system prompt travels in a
 * dedicated `system` field instead of the message list, and the answer arrives
 * as typed content blocks.
 */
export function createAnthropicProvider(config: AnthropicConfig): Provider {
  const baseUrl = config.baseUrl.replace(/\/+$/, "");
  const url = `${baseUrl}/messages`;

  return {
    kind: "anthropic",
    label: `anthropic:${config.model} @ ${baseUrl}`,
    model: config.model,
    async generate(request: GenerateRequest): Promise<GenerateResult> {
      const system = request.messages
        .filter((message: ChatMessage) => message.role === "system")
        .map((message: ChatMessage) => message.content)
        .join("\n\n");
      const conversation = request.messages
        .filter((message: ChatMessage) => message.role !== "system")
        .map((message: ChatMessage) => ({ role: message.role, content: message.content }));

      const startedAt = Date.now();
      const payload = await postJson({
        url,
        provider: "anthropic",
        headers: {
          "x-api-key": config.apiKey,
          "anthropic-version": "2023-06-01",
        },
        body: {
          model: config.model,
          max_tokens: config.maxTokens,
          // Omitted unless explicitly configured — temperature: 0 is a 400 on
          // current Claude models (Opus/Sonnet/Haiku).
          ...(config.temperature === undefined ? {} : { temperature: config.temperature }),
          ...(system === "" ? {} : { system }),
          messages: conversation,
        },
        timeoutMs: config.timeoutMs,
        maxRetries: config.maxRetries,
        retryDelayMs: config.retryDelayMs,
      });

      const parsed = MessagesSchema.safeParse(payload);
      if (!parsed.success) {
        throw new ProviderError(`anthropic response did not match the messages API: ${parsed.error.message}`);
      }

      const text = parsed.data.content
        .filter((block) => block.type === "text")
        .map((block) => block.text ?? "")
        .join("");

      return {
        text,
        latencyMs: Date.now() - startedAt,
        model: parsed.data.model ?? config.model,
        usage: {
          inputTokens: parsed.data.usage?.input_tokens,
          outputTokens: parsed.data.usage?.output_tokens,
        },
      };
    },
  };
}
