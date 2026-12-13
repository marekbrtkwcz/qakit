import { describe, expect, it } from "vitest";

const API_BASE_URL = (process.env.API_BASE_URL ?? "").replace(/\/+$/, "");

// qakit-optin: env=API_BASE_URL reason="live OpenAPI contract check runs when API_BASE_URL is configured"
describe.skipIf(!API_BASE_URL)("OpenAPI contract smoke", () => {
  it("serves /health matching the OpenAPI contract", async () => {
    const res = await fetch(`${API_BASE_URL}/health`);
    expect(res.status).toBe(200);
    expect(res.headers.get("content-type")).toContain("application/json");
    const body = (await res.json()) as { status?: string };
    expect(body.status).toBe("ok");
  });
});
