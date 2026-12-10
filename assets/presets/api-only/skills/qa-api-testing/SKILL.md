---
name: qa-api-testing
description: Enforce API & contract testing standards — typed client layer, strict Zod schema validation (2xx and RFC 7807 4xx), idempotency/concurrency checks, OpenAPI drift detection, and Biome linting.
---

# API & Contract Testing Standards (Constraints Only)

## Architecture
- **Typed Client Layer (`src/api/`):** Centralize base URL, headers, auth injection, and JSON parsing; never scatter raw `fetch()` calls across specs.
- **Strict Contract Validation (`src/schemas/`):** Parse response payloads with Zod schemas on every happy-path (`2xx`) AND error-path (`4xx` via RFC 7807 `ProblemDetailsSchema` in `src/schemas/error.schema.ts`) contract test so silent schema drift fails immediately.
- **Idempotency & Concurrency:** For mutating endpoints (`POST`/`PUT`/`DELETE`), verify repeated calls with the same `Idempotency-Key` do not duplicate side effects, and verify optimistic concurrency (`ETag` / `If-Match`) returns `409 Conflict` or `412 Precondition Failed` on stale writes.
- **Boundary & Negative Coverage:** Cover `4xx` validation/auth errors and malformed payloads alongside `2xx` flows.
- **OpenAPI Drift Check:** When `openapi.json` (or `OPENAPI_SPEC`) is present, run `npm run openapi:check` so undocumented or untested endpoints surface before `qa-planner` or `qa-review` signs off.

## Non-Negotiable Bans
- **Lifecycle Cleanup Only:** Tear down created records in `afterEach` / fixture hooks rather than ad-hoc `try/finally` blocks.
- **Zero Secret Leakage:** Redact `Authorization`, `Cookie`, and API key headers before logging request/response diagnostics.
- **Lint & Deterministic Runs:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs without shared mutable state.
