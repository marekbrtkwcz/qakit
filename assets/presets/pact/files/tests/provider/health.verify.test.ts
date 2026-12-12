import path from "node:path";
import { Verifier } from "@pact-foundation/pact";
import { describe, test } from "vitest";
import { getConfig } from "../../config/env.js";

const { providerBaseUrl } = getConfig();

describe("Provider contract verification", () => {
  // qakit-optin: env=PROVIDER_BASE_URL reason="verifies a running provider once configured"
  test.skipIf(!providerBaseUrl)("verifies generated consumer contracts against PROVIDER_BASE_URL", async () => {
    const verifier = new Verifier({
      provider: "qa-provider",
      providerBaseUrl,
      pactUrls: [path.resolve("pacts", "qa-consumer-qa-provider.json")],
      stateHandlers: {
        "service is healthy": async () => Promise.resolve(),
      },
    });

    await verifier.verifyProvider();
  });
});
