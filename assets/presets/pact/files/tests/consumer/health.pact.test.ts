import path from "node:path";
import { MatchersV3, PactV3 } from "@pact-foundation/pact";
import { describe, expect, test } from "vitest";
import { fetchHealth } from "../../src/client.js";

const provider = new PactV3({
  consumer: "qa-consumer",
  provider: "qa-provider",
  dir: path.resolve("pacts"),
});

describe("Health API consumer contract", () => {
  test("returns service health status", async () => {
    provider
      .given("service is healthy")
      .uponReceiving("a health check request")
      .withRequest({
        method: "GET",
        path: "/health",
        headers: { Accept: "application/json" },
      })
      .willRespondWith({
        status: 200,
        headers: { "Content-Type": "application/json" },
        body: {
          status: MatchersV3.like("ok"),
          version: MatchersV3.regex("^\\d+\\.\\d+\\.\\d+$", "1.0.0"),
        },
      });

    await provider.executeTest(async (mockServer) => {
      const health = await fetchHealth(mockServer.url);
      expect(health.status).toBe("ok");
      expect(health.version).toMatch(/^\d+\.\d+\.\d+$/);
    });
  });
});
