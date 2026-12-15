---
name: qa-site-crawl
description: Run bounded same-origin Playwright smoke-crawls over sitemap.xml and internal links to detect 4xx/5xx responses, console/page errors, broken images, and SEO meta regressions.
---

# Site Crawl Standards (Constraints Only)

## Scope & Safety
- **Same-Origin Only:** Never follow links outside the `BASE_URL` origin; normalize URLs (strip hashes, deduplicate trailing slashes) and skip non-HTML assets (`.pdf`, `.zip`, `.png`, `.jpg`, `.svg`, `mailto:`, `tel:`).
- **Hard Bounds:** Always enforce `CRAWL_MAX_PAGES` (default `40`) and `CRAWL_MAX_DEPTH` (default `3`) plus a polite delay or sequential BFS so staging/dev servers are never overloaded.
- **No Auth Bypass / No External Targets:** Crawl only your own application (`BASE_URL`); for authenticated areas, reuse Playwright `storageState` from `tests/auth.setup.ts`.

## Assertions Per Visited Page
- **HTTP Status:** Every visited document must return `< 400` (zero `404`/`5xx`).
- **Zero Runtime Noise:** Zero uncaught `pageerror` exceptions and zero `console.error` messages.
- **Media & Basic SEO Hygiene:** Assert zero broken visible `<img>` elements (`complete && naturalWidth > 0`), non-empty `<title>`, and a single non-empty `<h1>` (unless explicitly exempted).
- **Deterministic Report:** Write a structured JSON summary (`test-results/crawl-report.json`) sorted by URL so runs can be diffed before and after deployments.
