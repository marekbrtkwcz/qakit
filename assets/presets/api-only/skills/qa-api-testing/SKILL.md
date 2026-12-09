---
name: qa-api-testing
description: Enforce API & contract testing standards — typed client layer, strict Zod schema validation, isolated test data, lifecycle cleanup, and negative-path coverage.
---

# API & Contract Testing Standards (Constraints Only)

## Architecture
- **Typed Client Layer (`src/api/`):** Centralize base URL, headers, auth injection, and JSON parsing; never scatter raw `fetch()` calls across specs.
- **Strict Contract Validation (`src/schemas/`):** Parse response payloads with Zod schemas on every happy-path contract test so silent schema drift fails immediately.
- **Boundary & Negative Coverage:** Cover 4xx validation/auth errors and malformed payloads alongside 2xx flows.

## Non-Negotiable Bans
- **Lifecycle Cleanup Only:** Tear down created records in `afterEach` / fixture hooks rather than ad-hoc `try/finally` blocks.
- **Zero Secret Leakage:** Redact `Authorization`, `Cookie`, and API key headers before logging request/response diagnostics.
- **Deterministic Runs:** Every test must pass 2 consecutive runs without shared mutable state between test cases.
