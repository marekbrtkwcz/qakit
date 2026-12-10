import type { ZodType } from "zod";

export class HttpApiClient {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  async get<T>(path: string, schema: ZodType<T>): Promise<{ status: number; data: T }> {
    const res = await fetch(`${this.baseUrl}${path}`);
    if (!res.ok) {
      throw new Error(`GET ${path} failed with HTTP ${res.status}`);
    }
    const body: unknown = await res.json();
    return { status: res.status, data: schema.parse(body) };
  }

  // getRaw never throws on HTTP error status: error-contract tests (RFC 7807
  // Problem Details) need the 4xx/5xx status and body, not an exception.
  async getRaw(path: string): Promise<{ status: number; body: unknown }> {
    const res = await fetch(`${this.baseUrl}${path}`, { redirect: "manual" });
    const body: unknown = await res.json().catch(() => null);
    return { status: res.status, body };
  }
}
