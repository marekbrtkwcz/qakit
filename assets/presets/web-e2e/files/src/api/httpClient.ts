import type { APIRequestContext } from "@playwright/test";
import type { ZodType } from "zod";

export class ApiClient {
  constructor(private readonly request: APIRequestContext) {}

  async getJson<T>(url: string, schema: ZodType<T>): Promise<T> {
    const res = await this.request.get(url);
    if (!res.ok()) {
      throw new Error(`GET ${url} failed with HTTP ${res.status()}`);
    }
    const body: unknown = await res.json();
    return schema.parse(body);
  }
}
