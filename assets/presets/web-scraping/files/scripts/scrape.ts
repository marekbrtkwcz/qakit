import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import "dotenv/config";
import { chromium } from "playwright";
import { extractPage } from "../src/extractor.ts";
import { isAllowedByRobots, parseRobotsTxt } from "../src/robots.ts";

async function fetchHtml(url: string, userAgent: string, renderJS: boolean): Promise<string> {
  if (!renderJS) {
    const res = await fetch(url, {
      headers: { "User-Agent": userAgent },
      signal: AbortSignal.timeout(15_000),
    });
    if (!res.ok) {
      throw new Error(`HTTP ${res.status} fetching ${url}`);
    }
    return await res.text();
  }
  const browser = await chromium.launch({ headless: true });
  try {
    const context = await browser.newContext({ userAgent });
    const page = await context.newPage();
    await page.goto(url, { waitUntil: "domcontentloaded", timeout: 20_000 });
    return await page.content();
  } finally {
    await browser.close();
  }
}

async function main(): Promise<void> {
  const targetUrl = process.env.TARGET_URL ?? "https://example.com";
  const userAgent = process.env.USER_AGENT ?? "qakit-scraper/1.0";
  const renderJS = (process.env.RENDER_JS ?? "false").toLowerCase() === "true";
  const outputFile = process.env.OUTPUT_FILE ?? path.join("output", "records.jsonl");

  const parsed = new URL(targetUrl);
  try {
    const robotsRes = await fetch(new URL("/robots.txt", parsed.origin), {
      headers: { "User-Agent": userAgent },
      signal: AbortSignal.timeout(5_000),
    });
    if (robotsRes.ok) {
      const rules = parseRobotsTxt(await robotsRes.text(), userAgent);
      if (!isAllowedByRobots(parsed.pathname, rules)) {
        throw new Error(`Blocked by robots.txt for path ${parsed.pathname} on ${parsed.origin}`);
      }
    }
  } catch (err) {
    if (err instanceof Error && err.message.startsWith("Blocked by robots.txt")) {
      throw err;
    }
  }

  const html = await fetchHtml(targetUrl, userAgent, renderJS);
  const extracted = extractPage(html, targetUrl);

  mkdirSync(path.dirname(outputFile), { recursive: true });
  const lines = extracted.items.map((item) => JSON.stringify(item)).join("\n");
  writeFileSync(outputFile, lines ? `${lines}\n` : "", "utf8");
  console.log(`Extracted ${extracted.items.length} item(s) from ${extracted.sourceUrl} -> ${outputFile}`);
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : err);
  process.exit(1);
});
