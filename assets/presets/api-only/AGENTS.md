# AGENTS.md (Project Overlay — api-only)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Base URL:** Configured via `API_BASE_URL` (defaults to `http://localhost:3000`).
- **Layers:** `src/api/` (typed HTTP client) -> `src/schemas/` (Zod contracts) -> `tests/` (API & contract tests).

## 2. Verification Commands (Quality Gates)
- **Typecheck:** `npm run typecheck`
- **Test (single run):** `npm test`
- **Test (green twice in a row):** `npm test && npm test`
- **Runtime:** Node.js 23.6+ (native TypeScript type stripping for `node --test`).

## 3. Environment & Auth Notes
- Keep API keys and tokens in `.env` (gitignored). Never print raw tokens or cookies in assertion failures.

## 4. Architecture Conventions
- Validate every response contract with Zod schemas in `src/schemas/`.
- Keep tests independent and idempotent; clean up created resources in lifecycle hooks (`afterEach`).

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
