---
name: qa-web-scraping
description: Enforce ethical, deterministic web scraping and data extraction standards with Cheerio, Playwright, Zod schema validation, robots.txt compliance, rate limiting, and offline HTML fixture tests.
---

# Web Scraping & Data Extraction Standards (Constraints Only)

## Architecture
- **Pure Parser vs Transport Separation:** Keep HTML/DOM parsing (`src/extractor.ts` using `cheerio` + `zod`) 100% pure and side-effect-free; keep HTTP `fetch` / Playwright rendering, retries, and file I/O in `scripts/scrape.ts`.
- **Schema-First Extraction:** Validate every extracted record with a strict `zod` schema (`schema.parse(...)`) before emitting JSONL/CSV so upstream markup drift fails loudly instead of silently emitting `undefined` fields.
- **Prefer Structured Data First:** Extract JSON-LD (`<script type="application/ld+json">`), OpenGraph/meta tags, or semantic attributes before falling back to CSS selectors; avoid brittle positional selectors (`nth-child`).
- **Playwright Only When Needed:** Default to fast HTTP `fetch` + `cheerio` for static/SSR pages; launch Playwright only when content is client-rendered, and reuse one browser context per run.

## Compliance & Test Hygiene (Non-Negotiable)
- **Respect `robots.txt` & Rate Limits:** Always evaluate `robots.txt` (`src/robots.ts`) before fetching and enforce a polite per-host delay (`RATE_LIMIT_MS`, default `>= 500ms`) plus an honest `User-Agent`.
- **Zero Anti-Bot / CAPTCHA Bypass:** Never implement CAPTCHA solvers, stealth/fingerprint spoofing, or access-control workarounds.
- **100% Offline Unit & Regression Tests:** Test every extractor and `robots.txt` rule against saved, sanitized HTML snapshots in `tests/fixtures/` — never make live network calls in `npm test`.
- **Green Twice & Clean Repo:** Pass `npm run lint`, `npm run typecheck`, and `npm test` twice in a row; keep `output/` gitignored.
