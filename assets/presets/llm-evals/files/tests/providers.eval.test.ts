import http from "node:http";
import type { AddressInfo } from "node:net";
import { afterEach, describe, expect, test } from "vitest";
import { createAnthropicProvider } from "../src/providers/anthropic.js";
import { createOpenAIProvider } from "../src/providers/openai.js";
import { createTargetProvider } from "../src/providers/target.js";
import { ProviderError } from "../src/providers/types.js";

interface Recorded {
  url?: string;
  method?: string;
  headers?: http.IncomingHttpHeaders;
  body?: unknown;
}

interface FakeServer {
  url: string;
  calls: Recorded[];
  close: () => Promise<void>;
}

type Handler = (call: Recorded, index: number, res: http.ServerResponse) => void;

const servers: FakeServer[] = [];

async function startServer(handler: Handler): Promise<FakeServer> {
  const calls: Recorded[] = [];
  const server = http.createServer((req, res) => {
    let raw = "";
    req.on("data", (chunk) => {
      raw += chunk;
    });
    req.on("end", () => {
      const call: Recorded = { url: req.url, method: req.method, headers: req.headers };
      try {
        call.body = raw === "" ? undefined : JSON.parse(raw);
      } catch {
        call.body = raw;
      }
      calls.push(call);
      handler(call, calls.length - 1, res);
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;
  const fake: FakeServer = {
    url: `http://127.0.0.1:${port}`,
    calls,
    close: () => new Promise<void>((resolve) => server.close(() => resolve())),
  };
  servers.push(fake);
  return fake;
}

function json(res: http.ServerResponse, status: number, payload: unknown): void {
  res.writeHead(status, { "content-type": "application/json" });
  res.end(JSON.stringify(payload));
}

afterEach(async () => {
  await Promise.all(servers.splice(0).map((server) => server.close()));
});

describe("OpenAI-compatible adapter", () => {
  test("posts chat-completions with the pinned model and normalises the answer", async () => {
    const server = await startServer((_call, _index, res) =>
      json(res, 200, {
        model: "gpt-4o-mini-2024-07-18",
        choices: [{ message: { content: "You can request a refund within 30 days." } }],
        usage: { prompt_tokens: 11, completion_tokens: 7 },
      }),
    );

    const provider = createOpenAIProvider({
      model: "gpt-4o-mini",
      baseUrl: server.url,
      apiKey: "sk-test",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 0,
    });
    const result = await provider.generate({ messages: [{ role: "user", content: "refund?" }] });

    expect(result.text).toContain("30 days");
    expect(result.model).toBe("gpt-4o-mini-2024-07-18");
    expect(result.usage).toEqual({ inputTokens: 11, outputTokens: 7 });
    expect(provider.label).toContain("gpt-4o-mini");

    const [call] = server.calls;
    expect(call?.url).toBe("/chat/completions");
    expect(call?.headers?.authorization).toBe("Bearer sk-test");
    expect(call?.body).toMatchObject({ model: "gpt-4o-mini", temperature: 0 });
  });

  test("honours a base URL path prefix (Mistral/poolside-style gateways)", async () => {
    const server = await startServer((_call, _index, res) =>
      json(res, 200, { choices: [{ message: { content: "ok" } }] }),
    );

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: `${server.url}/v1/`,
      apiKey: "k",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 0,
    });
    await provider.generate({ messages: [{ role: "user", content: "hi" }] });

    expect(server.calls[0]?.url).toBe("/v1/chat/completions");
  });

  test("retries a 429 and succeeds on the next attempt", async () => {
    const server = await startServer((_call, index, res) => {
      if (index === 0) {
        json(res, 429, { error: "rate limited" });
        return;
      }
      json(res, 200, { choices: [{ message: { content: "second try" } }] });
    });

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 1,
      retryDelayMs: 0,
    });
    const result = await provider.generate({ messages: [{ role: "user", content: "hi" }] });

    expect(result.text).toBe("second try");
    expect(server.calls).toHaveLength(2);
  });

  test("gives up after the retry budget with the provider body quoted", async () => {
    const server = await startServer((_call, _index, res) => json(res, 500, { error: "upstream exploded" }));

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 2,
      retryDelayMs: 0,
    });

    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toBeInstanceOf(
      ProviderError,
    );
    expect(server.calls).toHaveLength(3);
    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toThrow(
      /HTTP 500.*upstream exploded/,
    );
  });

  test("does not retry a rejected key", async () => {
    const server = await startServer((_call, _index, res) => json(res, 401, { error: "invalid api key" }));

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: server.url,
      apiKey: "bad",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 3,
      retryDelayMs: 0,
    });

    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toThrow(/HTTP 401/);
    expect(server.calls).toHaveLength(1);
  });

  test("aborts a slow provider instead of blowing the latency budget", async () => {
    const server = await startServer((_call, _index, res) => {
      setTimeout(() => json(res, 200, { choices: [{ message: { content: "too late" } }] }), 300);
    });

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0,
      timeoutMs: 50,
      maxRetries: 2,
      retryDelayMs: 0,
    });

    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toThrow(/timed out/);
    // A timeout is a latency verdict, not a transient failure: no retries.
    expect(server.calls).toHaveLength(1);
  });

  test("rejects a response that is not a chat completion", async () => {
    const server = await startServer((_call, _index, res) => json(res, 200, { nope: true }));

    const provider = createOpenAIProvider({
      model: "m",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0,
      timeoutMs: 2000,
      maxRetries: 0,
    });

    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toThrow(
      /did not match chat-completions/,
    );
  });
});

describe("Anthropic adapter", () => {
  test("carries the system prompt separately and joins text blocks", async () => {
    const server = await startServer((_call, _index, res) =>
      json(res, 200, {
        model: "claude-3-5-haiku-20241022",
        content: [
          { type: "text", text: "99.9% " },
          { type: "tool_use", id: "tool-1" },
          { type: "text", text: "[doc:sla]" },
        ],
        usage: { input_tokens: 12, output_tokens: 6 },
      }),
    );

    const provider = createAnthropicProvider({
      model: "claude-3-5-haiku-20241022",
      baseUrl: server.url,
      apiKey: "sk-ant-test",
      temperature: 0,
      maxTokens: 256,
      timeoutMs: 2000,
      maxRetries: 0,
    });
    const result = await provider.generate({
      messages: [
        { role: "system", content: "Answer with citations." },
        { role: "user", content: "What is the SLA?" },
      ],
    });

    expect(result.text).toBe("99.9% [doc:sla]");
    expect(result.usage).toEqual({ inputTokens: 12, outputTokens: 6 });

    const [call] = server.calls;
    expect(call?.url).toBe("/messages");
    expect(call?.headers?.["x-api-key"]).toBe("sk-ant-test");
    expect(call?.headers?.["anthropic-version"]).toBe("2023-06-01");
    expect(call?.body).toMatchObject({
      model: "claude-3-5-haiku-20241022",
      max_tokens: 256,
      system: "Answer with citations.",
      messages: [{ role: "user", content: "What is the SLA?" }],
    });
  });

  test("omits temperature unless explicitly configured (400 on current Claude models)", async () => {
    const server = await startServer((_call, _index, res) =>
      json(res, 200, { model: "claude", content: [{ type: "text", text: "ok" }] }),
    );

    const without = createAnthropicProvider({
      model: "claude",
      baseUrl: server.url,
      apiKey: "k",
      maxTokens: 64,
      timeoutMs: 2000,
      maxRetries: 0,
    });
    await without.generate({ messages: [{ role: "user", content: "hi" }] });
    expect(server.calls[0]?.body).not.toHaveProperty("temperature");

    const withTemp = createAnthropicProvider({
      model: "claude",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0.7,
      maxTokens: 64,
      timeoutMs: 2000,
      maxRetries: 0,
    });
    await withTemp.generate({ messages: [{ role: "user", content: "hi" }] });
    expect(server.calls[1]?.body).toMatchObject({ temperature: 0.7 });
  });

  test("rejects a body without typed content blocks", async () => {
    const server = await startServer((_call, _index, res) => json(res, 200, { completion: "oops" }));

    const provider = createAnthropicProvider({
      model: "claude",
      baseUrl: server.url,
      apiKey: "k",
      temperature: 0,
      maxTokens: 32,
      timeoutMs: 2000,
      maxRetries: 0,
    });

    await expect(provider.generate({ messages: [{ role: "user", content: "hi" }] })).rejects.toThrow(
      /messages API/,
    );
  });
});

describe("custom target adapter", () => {
  test("keeps the legacy {id, input} -> {text} contract", async () => {
    const server = await startServer((_call, _index, res) => json(res, 200, { text: "live-answer-42" }));

    const provider = createTargetProvider({ url: server.url, timeoutMs: 2000, maxRetries: 0 });
    const result = await provider.generate({
      messages: [{ role: "user", content: "can I get a refund?" }],
      caseId: "refund-policy",
    });

    expect(result.text).toBe("live-answer-42");
    expect(server.calls[0]?.body).toEqual({ id: "refund-policy", input: "can I get a refund?" });
  });

  test("an unexpected body yields an empty answer instead of crashing the suite", async () => {
    const server = await startServer((_call, _index, res) => json(res, 200, { answer: "wrong field" }));

    const provider = createTargetProvider({ url: server.url, timeoutMs: 2000, maxRetries: 0 });
    const result = await provider.generate({ messages: [{ role: "user", content: "hi" }] });

    expect(result.text).toBe("");
  });
});
