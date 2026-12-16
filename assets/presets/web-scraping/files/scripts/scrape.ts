import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { chromium } from "playwright";
import { getConfig } from "../config/env.ts";
import { extractPage } from "../src/extractor.ts";
import { isAllowedByRobots, parseRobotsTxt } from "../src/robots.ts";

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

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
  const config = getConfig();
  const targetUrl = config.TARGET_URL;
  const userAgent = config.USER_AGENT;
  const renderJS = config.RENDER_JS;
  const outputFile = config.OUTPUT_FILE;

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

  // Polite per-host delay before the main fetch, enforced via RATE_LIMIT_MS
  // (see skills/qa-web-scraping/SKILL.md).
  if (config.RATE_LIMIT_MS > 0) {
    await sleep(config.RATE_LIMIT_MS);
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
