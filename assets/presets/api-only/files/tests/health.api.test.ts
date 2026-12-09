import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { HttpApiClient } from "../src/api/client.ts";
import { HealthContractSchema } from "../src/schemas/example.schema.ts";

const baseUrl = process.env.API_BASE_URL ?? "http://localhost:3000";

describe("Health API contract", () => {
  it("returns valid health contract", async () => {
    const client = new HttpApiClient(baseUrl);
    const { status, data } = await client.get("/health", HealthContractSchema);
    assert.equal(status, 200);
    assert.equal(data.status, "ok");
  });
});
