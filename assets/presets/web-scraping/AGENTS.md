# AGENTS.md (Web Scraping & Data Extraction Project Overlay)

> This file is owned by your repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills.

## 1. Domain Glossary
- **Extractor (`src/extractor.ts`):** Pure HTML-to-record parser using `cheerio` + `zod` schema validation. Never performs network calls so every parser is unit-tested deterministically against saved HTML fixtures.
- **Compliance Guard (`src/robots.ts`):** Parses `robots.txt` rules and enforces polite per-host rate limiting (`RATE_LIMIT_MS`).
- **Runner (`scripts/scrape.ts`):** Fetches target pages (HTTP `fetch` by default, or Playwright when JS rendering is required), checks `robots.txt`, runs the extractor, and writes validated records to `output/*.jsonl`.
- **HTML Fixtures (`tests/fixtures/`):** Sanitized, offline HTML snapshots pinning parser behavior so CI tests run with zero network access.

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Tests (offline fixture tests, green twice):** `npm test && npm test`
- **Run scraper (local / staging):** `TARGET_URL=https://example.com npm run scrape`

## 3. Compliance & Environment Notes
- Always copy `.env.example` to `.env` (never commit `.env` or scraped `output/`).
- Respect `robots.txt`, target Terms of Service, and polite `RATE_LIMIT_MS`; **never** bypass CAPTCHAs, paywalls, login walls, or anti-bot challenges.
- Never hit live third-party websites inside unit/regression tests — test extractors strictly against `tests/fixtures/*.html`.

## 4. Architecture Conventions
- Keep HTML parsing (`src/extractor.ts`) strictly decoupled from transport (`scripts/scrape.ts`).
- Every extracted record MUST pass `zod` schema validation before being written to JSONL/CSV.
- Prefer semantic HTML attributes, JSON-LD (`<script type="application/ld+json">`), and stable headings over fragile positional CSS chains.
