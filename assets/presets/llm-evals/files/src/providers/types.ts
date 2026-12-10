/** One message in a provider-neutral conversation. */
export interface ChatMessage {
  role: "system" | "user" | "assistant";
  content: string;
}

/** What a provider needs to answer one eval case. */
export interface GenerateRequest {
  messages: ChatMessage[];
  /** Stable dataset id, forwarded to system-under-test targets that key on it. */
  caseId?: string;
}

/** What every adapter returns, normalised so grading never sees vendor JSON. */
export interface GenerateResult {
  text: string;
  latencyMs: number;
  model: string;
  usage?: { inputTokens?: number; outputTokens?: number };
}

/** A provider adapter: OpenAI-compatible, Anthropic, or a custom target. */
export interface Provider {
  readonly kind: "openai" | "anthropic" | "target";
  /** Human-readable identity for the report, never containing credentials. */
  readonly label: string;
  readonly model: string;
  generate(request: GenerateRequest): Promise<GenerateResult>;
}

/** Configuration, HTTP and quota failures surfaced by an adapter. */
export class ProviderError extends Error {
  readonly status?: number;
  /** Whether repeating the same request could plausibly succeed. */
  readonly retryable: boolean;

  constructor(message: string, options: { status?: number; retryable?: boolean; cause?: unknown } = {}) {
    super(message, { cause: options.cause });
    this.name = "ProviderError";
    this.status = options.status;
    this.retryable = options.retryable ?? false;
  }
}

/** True for failures that no retry can fix (bad key, missing model, bad request). */
export function isFatalProviderError(error: unknown): boolean {
  if (!(error instanceof ProviderError)) {
    return false;
  }
  return error.status === 401 || error.status === 403 || error.status === 404;
}
