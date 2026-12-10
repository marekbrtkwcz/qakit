# AGENTS.md (Project Overlay — pact)

> This file is owned by this repository (`managed: false` in `.qakit.json`).
> `qakit` will never overwrite it. Rules defined here ALWAYS override global skills and agent defaults.

## 1. Domain Glossary
- **Consumer Client (`src/client.ts`):** Real HTTP client exercised against the Pact mock server.
- **Consumer Contracts (`tests/consumer/*.pact.test.ts`):** Generate JSON contracts into `pacts/`.
- **Provider Verification (`tests/provider/*.verify.test.ts`):** Replays generated contracts against `PROVIDER_BASE_URL`.

## 2. Verification Commands (Quality Gates)
- **Lint (Biome):** `npm run lint`
- **Typecheck:** `npm run typecheck`
- **Consumer contract tests (single run):** `npm test`
- **Consumer contract tests (green twice in a row):** `npm test && npm test`
- **Provider verification (against live/local SUT):** `PROVIDER_BASE_URL=http://localhost:3000 npm run verify:provider`

## 3. Environment & Auth Notes
- Keep `PACT_BROKER_BASE_URL` and `PACT_BROKER_TOKEN` in `.env` (gitignored) or CI secrets. Never print tokens in logs.

## 4. Architecture Conventions
- Use `MatchersV3` for all dynamic values (IDs, timestamps, cursors) and declare only fields the consumer reads.
- Every `given(...)` provider state must be backed by a deterministic, idempotent `stateHandler`.

## 5. Known Legacy Exceptions
- *(Document intentional exceptions here.)*
