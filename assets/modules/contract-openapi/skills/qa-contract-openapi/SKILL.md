---
name: qa-contract-openapi
description: Derive contract test plans from OpenAPI specifications and run schema-driven API verification (Schemathesis or Dredd) to detect undocumented status codes, payload drift, and auth gaps.
---

# OpenAPI Contract Testing Skill (`qa-contract-openapi`)

Use this skill alongside `qa-planner` and `qa-writer` whenever a service exposes an HTTP API documented by an OpenAPI 3.x specification (`openapi.yaml` / `openapi.json`). It complements consumer-driven `pact` tests by verifying the provider against its published schema.

## 1. Planning From OpenAPI (`qa-planner`)
Before writing tests, inspect the OpenAPI document and derive test cases for:
- **Every operation (`path` + `method`)**: happy path (`2xx`), validation errors (`400`/`422`), missing resource (`404`), and conflict (`409`) where declared.
- **Security schemes**: unauthenticated (`401`) and insufficient-scope (`403`) requests for every protected operation.
- **Response contracts**: `Content-Type`, required fields, enum bounds, nullable vs non-nullable fields, and error payload shape.
- **Breaking changes**: removed fields, narrowed types, new required request fields, or changed status codes.

## 2. Running Schema-Driven Verification
- **Schemathesis (Python / polyglot HTTP):**
  ```bash
  schemathesis run openapi.yaml --url "$API_BASE_URL" --checks all
  ```
  - Against a Python ASGI/WSGI app in-process (fast, zero network): load the app with `schemathesis.from_asgi("/openapi.json", app)` or `schemathesis.from_wsgi(...)`.
- **Dredd (Node.js / polyglot HTTP):**
  ```bash
  npx dredd openapi.yaml "$API_BASE_URL"
  ```
- **Deterministic seeding:** Pin `--hypothesis-seed` when reproducing a Schemathesis counterexample, then convert the minimal failing case into a permanent unit/integration regression test.

## 3. Non-Negotiable Rules
1. **Treat `5xx` responses as contract failures** — malformed inputs must return `400`/`422`, never unhandled `500` errors.
2. **Never weaken the OpenAPI schema** (e.g., removing `required` or widening types to `any`) just to make a failing contract test pass; fix the implementation or document an intentional versioned change.
3. **Configuration-gated live tests** that require `API_BASE_URL` must carry a `qakit-optin: env=API_BASE_URL reason="..."` comment next to the skip guard so `qakit audit` distinguishes intentional environment opt-ins from silent skips.
4. **Never leak real secrets** into `openapi.yaml` examples or Schemathesis auth headers; read tokens exclusively from environment variables.
