---
name: site-crawl
description: Automated same-origin Playwright smoke-crawler for sitemap.xml and internal links checking 4xx/5xx, console/page errors, broken images, and SEO meta tags.
presets: web-e2e
---

# Site Crawl Module

Attaches the `qa-site-crawl` skill and a deterministic, bounded Playwright smoke-crawler (`tests/crawl.spec.ts`) scoped strictly to `BASE_URL`.
