import assert from "node:assert/strict";
import http from "node:http";
import type { AddressInfo } from "node:net";
import { after, before, describe, it } from "node:test";
import { HttpApiClient } from "../src/api/client.ts";

// Regression tests for the error contract (RFC 7807) and redirect hardening:
// - getRaw must NOT throw on 4xx/5xx so Problem Details can be asserted.
// - requests must use redirect: "manual" so a 3xx can never lead a fetch
//   outside the intended target (e.g. to a metadata or attacker host).

let target: http.Server;
let outside: http.Server;
let targetURL: string;
let outsideURL: string;

const SECRET = "TOP-SECRET-OUTSIDE-TARGET";

before(async () => {
  outside = http.createServer((req, res) => {
    res.setHeader("content-type", "text/plain");
    res.end(SECRET);
  });
  target = http.createServer((req, res) => {
    if (req.url === "/redirect-outside") {
      res.writeHead(302, { location: `${outsideURL}/secret` });
      res.end();
      return;
    }
    if (req.url === "/problem") {
      res.writeHead(400, { "content-type": "application/problem+json" });
      res.end(
        JSON.stringify({
          type: "https://example.com/problems/invalid-request",
          title: "Invalid request",
          status: 400,
          detail: "name must not be empty",
        })
      );
      return;
    }
    res.writeHead(404, { "content-type": "application/problem+json" });
    res.end(JSON.stringify({ type: "about:blank", title: "Not Found", status: 404 }));
  });
  await new Promise<void>((resolve) => outside.listen(0, "127.0.0.1", resolve));
  outsideURL = `http://127.0.0.1:${(outside.address() as AddressInfo).port}`;
  await new Promise<void>((resolve) => target.listen(0, "127.0.0.1", resolve));
  targetURL = `http://127.0.0.1:${(target.address() as AddressInfo).port}`;
});

after(async () => {
  await new Promise((resolve) => target.close(resolve));
  await new Promise((resolve) => outside.close(resolve));
});

describe("Error contract (RFC 7807) via getRaw", () => {
  it("returns the 4xx status and Problem Details body without throwing", async () => {
    const client = new HttpApiClient(targetURL);
    const { status, body } = await client.getRaw("/problem");
    assert.equal(status, 400);
    const problem = body as Record<string, unknown>;
    assert.equal(problem.status, 400);
    assert.equal(typeof problem.type, "string");
    assert.equal(typeof problem.title, "string");
    assert.equal(problem.detail, "name must not be empty");
  });

  it("get() still throws on 4xx (only getRaw is exception-free)", async () => {
    const client = new HttpApiClient(targetURL);
    await assert.rejects(
      // The schema is irrelevant here; get() must fail before parsing.
      client.get("/problem", { parse: (v: unknown) => v } as never),
      /HTTP 400/
    );
  });
});

describe("Redirect hardening (redirect: manual)", () => {
  it("does not follow a 3xx to a non-target origin", async () => {
    const client = new HttpApiClient(targetURL);
    const { status, body } = await client.getRaw("/redirect-outside");
    assert.equal(status, 302, "the 3xx itself must be observed, not followed");
    assert.ok(!JSON.stringify(body).includes(SECRET), "response body must not come from the redirect target");
  });

  it("raw fetch with redirect manual exposes the Location instead of following it", async () => {
    const res = await fetch(`${targetURL}/redirect-outside`, { redirect: "manual" });
    assert.equal(res.status, 302);
    assert.equal(res.headers.get("location"), `${outsideURL}/secret`);
    assert.ok(!(await res.text()).includes(SECRET));
  });
});
