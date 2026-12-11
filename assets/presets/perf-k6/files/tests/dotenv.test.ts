import assert from "node:assert/strict";
import { describe, test } from "node:test";
import { withDotenv } from "../scripts/dotenv.ts";

describe("withDotenv (what .env may pass to k6)", () => {
  test("fills in BASE_URL when it is unset or empty", () => {
    assert.equal(withDotenv({}, "BASE_URL=http://sut:8080").BASE_URL, "http://sut:8080");
    assert.equal(withDotenv({ BASE_URL: "" }, "BASE_URL=http://sut:8080").BASE_URL, "http://sut:8080");
  });

  test("a real environment variable wins over .env", () => {
    assert.equal(withDotenv({ BASE_URL: "http://ci" }, "BASE_URL=http://sut:8080").BASE_URL, "http://ci");
  });

  test("never forwards kill-switch or load-shaping variables", () => {
    assert.deepEqual(withDotenv({}, "QAKIT_HEAVY_OK=1\nPROFILE=load\nK6_VUS=500\nK6_STAGES=1m:500"), {});
  });
});
