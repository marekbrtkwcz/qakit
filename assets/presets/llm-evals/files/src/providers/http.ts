import { ProviderError } from "./types.js";

/** How long an error body is quoted back: long enough to debug, short enough to read. */
const ERROR_EXCERPT_CHARS = 400;

export interface PostJsonOptions {
  url: string;
  /** Provider name used in error messages, e.g. "openai". */
  provider: string;
  headers: Record<string, string>;
  body: unknown;
  timeoutMs: number;
  /** Extra attempts after the first one (0 disables retries). */
  maxRetries: number;
  /** First backoff step in ms; doubles per retry. Tests set it to 0. */
  retryDelayMs?: number;
}

/**
 * POSTs JSON with a hard timeout and bounded retries. Only failures that can
 * plausibly heal are retried (429 and 5xx); a 401 or a malformed body fails fast
 * so a broken key does not burn the whole dataset's latency budget.
 */
export async function postJson(options: PostJsonOptions): Promise<unknown> {
  const attempts = Math.max(0, options.maxRetries) + 1;
  let lastError: ProviderError | undefined;

  for (let attempt = 1; attempt <= attempts; attempt++) {
    try {
      return await postOnce(options);
    } catch (error) {
      const providerError = asProviderError(error, options.provider);
      lastError = providerError;
      if (!providerError.retryable || attempt === attempts) {
        throw providerError;
      }
      await sleep(backoffMs(options.retryDelayMs ?? 200, attempt));
    }
  }

  throw lastError ?? new ProviderError(`${options.provider}: request failed`);
}

async function postOnce(options: PostJsonOptions): Promise<unknown> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), options.timeoutMs);

  try {
    const response = await fetch(options.url, {
      method: "POST",
      headers: { "content-type": "application/json", ...options.headers },
      body: JSON.stringify(options.body),
      signal: controller.signal,
    });
    const raw = await response.text();

    if (!response.ok) {
      throw new ProviderError(`${options.provider} returned HTTP ${response.status}: ${excerpt(raw)}`, {
        status: response.status,
        retryable: shouldRetryStatus(response.status),
      });
    }

    try {
      return JSON.parse(raw) as unknown;
    } catch (error) {
      throw new ProviderError(`${options.provider} returned a non-JSON body: ${excerpt(raw)}`, { cause: error });
    }
  } catch (error) {
    if (error instanceof ProviderError) {
      throw error;
    }
    if (controller.signal.aborted) {
      // A timeout is a latency verdict, not a transient blip: retrying would
      // double the budget the eval is trying to measure.
      throw new ProviderError(`${options.provider} timed out after ${options.timeoutMs}ms`);
    }
    throw new ProviderError(`${options.provider} request failed: ${messageOf(error)}`, { retryable: true, cause: error });
  } finally {
    clearTimeout(timer);
  }
}

function shouldRetryStatus(status: number): boolean {
  return status === 408 || status === 425 || status === 429 || status >= 500;
}

function backoffMs(base: number, attempt: number): number {
  const limit = 5000;
  return Math.min(base * 2 ** (attempt - 1), limit);
}

function asProviderError(error: unknown, provider: string): ProviderError {
  if (error instanceof ProviderError) {
    return error;
  }
  return new ProviderError(`${provider}: ${messageOf(error)}`, { cause: error });
}

function excerpt(raw: string): string {
  const text = raw.trim();
  if (text === "") {
    return "<empty body>";
  }
  return text.length > ERROR_EXCERPT_CHARS ? `${text.slice(0, ERROR_EXCERPT_CHARS)}…` : text;
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function sleep(ms: number): Promise<void> {
  if (ms <= 0) {
    return Promise.resolve();
  }
  return new Promise((resolve) => setTimeout(resolve, ms));
}
