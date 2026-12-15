import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { extractPage } from "../src/extractor.ts";
import { isAllowedByRobots, parseRobotsTxt } from "../src/robots.ts";

test("extractPage parses sanitized HTML fixture deterministically", () => {
  const html = readFileSync(path.join(import.meta.dirname, "fixtures", "sample.html"), "utf8");
  const res = extractPage(html, "https://example.com/catalog");

  assert.equal(res.pageTitle, "Catalog Sample");
  assert.equal(res.items.length, 2);
  assert.deepEqual(res.items[0], {
    title: "Starter Plan",
    url: "https://example.com/plans/starter",
    summary: "Deterministic extraction starter.",
  });
});

test("parseRobotsTxt and isAllowedByRobots enforce Disallow and Crawl-delay", () => {
  const rules = parseRobotsTxt(
    `
User-agent: *
Disallow: /private/
Crawl-delay: 2
`,
    "qakit-scraper/1.0",
  );

  assert.equal(rules.crawlDelayMs, 2000);
  assert.equal(isAllowedByRobots("/public/items", rules), true);
  assert.equal(isAllowedByRobots("/private/export", rules), false);
});
