import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expect, test } from "@playwright/test";

interface CrawlPageResult {
  url: string;
  depth: number;
  status: number;
  title: string;
  h1Count: number;
  brokenImages: string[];
  consoleErrors: string[];
  pageErrors: string[];
}

const SKIP_EXT_RE = /\.(?:pdf|zip|gz|tar|png|jpe?g|gif|webp|svg|ico|mp4|mp3|woff2?|css|js|json|xml)$/i;

function normalizeSameOrigin(rawHref: string, base: URL): string | null {
  try {
    const parsed = new URL(rawHref, base);
    if (parsed.origin !== base.origin) return null;
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return null;
    if (SKIP_EXT_RE.test(parsed.pathname)) return null;
    parsed.hash = "";
    const normalized = parsed.toString();
    return normalized.endsWith("/") && parsed.pathname !== "/" ? normalized.slice(0, -1) : normalized;
  } catch {
    return null;
  }
}

test.describe("Site smoke-crawl @crawl", () => {
  test("all reachable same-origin pages load cleanly without 4xx/5xx or runtime errors", async ({ page, request }) => {
    const baseURL = process.env.BASE_URL ?? "http://localhost:3000";
    const origin = new URL(baseURL);
    const maxPages = Number.parseInt(process.env.CRAWL_MAX_PAGES ?? "40", 10);
    const maxDepth = Number.parseInt(process.env.CRAWL_MAX_DEPTH ?? "3", 10);

    const queue: Array<{ url: string; depth: number }> = [];
    const seen = new Set<string>();
    const enqueue = (raw: string, depth: number) => {
      if (depth > maxDepth) return;
      const norm = normalizeSameOrigin(raw, origin);
      if (norm && !seen.has(norm)) {
        seen.add(norm);
        queue.push({ url: norm, depth });
      }
    };

    // Seed from sitemap.xml when available, always including the root URL.
    enqueue(origin.toString(), 0);
    // Optional sitemap.xml; a missing one must not fail the crawl — BFS from root still runs.
    const sm = await request
      .get(new URL("/sitemap.xml", origin).toString(), { timeout: 5_000 })
      .catch(() => null);
    if (sm?.ok()) {
      const xml = await sm.text();
      for (const match of xml.matchAll(/<loc>([^<]+)<\/loc>/gi)) {
        enqueue(match[1].trim(), 0);
      }
    }

    const results: CrawlPageResult[] = [];
    while (queue.length > 0 && results.length < maxPages) {
      const current = queue.shift();
      if (!current) break;

      const consoleErrors: string[] = [];
      const pageErrors: string[] = [];
      const onConsole = (msg: { type: () => string; text: () => string }) => {
        if (msg.type() === "error") consoleErrors.push(msg.text());
      };
      const onPageError = (err: Error) => pageErrors.push(err.message);
      page.on("console", onConsole);
      page.on("pageerror", onPageError);

      const response = await page.goto(current.url, { waitUntil: "domcontentloaded", timeout: 15_000 });
      const status = response?.status() ?? 0;

      const meta = await page.evaluate(() => {
        const title = document.title.trim();
        const h1Count = document.querySelectorAll("h1").length;
        const brokenImages = Array.from(document.querySelectorAll("img"))
          .filter((img) => img.complete && img.naturalWidth === 0)
          .map((img) => img.getAttribute("src") ?? "(no src)");
        const links = Array.from(document.querySelectorAll("a[href]"))
          .map((a) => a.getAttribute("href") ?? "")
          .filter(Boolean);
        return { title, h1Count, brokenImages, links };
      });

      page.off("console", onConsole);
      page.off("pageerror", onPageError);

      results.push({
        url: current.url,
        depth: current.depth,
        status,
        title: meta.title,
        h1Count: meta.h1Count,
        brokenImages: meta.brokenImages,
        consoleErrors,
        pageErrors,
      });

      if (current.depth < maxDepth) {
        for (const href of meta.links) {
          enqueue(href, current.depth + 1);
        }
      }
    }

    results.sort((a, b) => a.url.localeCompare(b.url));
    const reportPath = path.join("test-results", "crawl-report.json");
    mkdirSync(path.dirname(reportPath), { recursive: true });
    writeFileSync(reportPath, `${JSON.stringify({ baseURL, crawled: results.length, pages: results }, null, 2)}\n`, "utf8");

    const failures = results.filter(
      (r) => r.status === 0 || r.status >= 400 || r.consoleErrors.length > 0 || r.pageErrors.length > 0 || r.brokenImages.length > 0 || r.title === "",
    );
    expect(failures, `Crawl failures (see ${reportPath}):\n${JSON.stringify(failures, null, 2)}`).toEqual([]);
  });
});
