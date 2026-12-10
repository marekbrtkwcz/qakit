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
}
