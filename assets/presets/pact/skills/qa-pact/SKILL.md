---
name: qa-pact
description: Enforce Consumer-Driven Contract Testing (Pact V3/V4) standards — minimal consumer expectations, type/regex matchers, isolated provider state handlers, and secret-free broker configuration.
---

# Pact Consumer-Driven Contract Testing Standards (Constraints Only)

## Architecture
- **Consumer Specs (`tests/consumer/*.pact.test.ts`):** Test the real consumer HTTP client (`src/client.ts`) against Pact's mock server so generated contracts in `pacts/` reflect actual serialization, headers, and response parsing.
- **Minimal Expectations (Postel's Law):** Only assert fields the consumer actually reads; extra provider fields must not break consumer contracts.
- **Matchers Over Literals:** Use `MatchersV3` (`like`, `eachLike`, `regex`, `iso8601DateTimeWithMillis`, `integer`) for dynamic values (IDs, timestamps, tokens) instead of brittle literal strings.
- **Isolated Provider States (`tests/provider/`):** Every `given("...")` interaction must have a deterministic provider `stateHandler` that seeds and cleans up only its own state.

## Non-Negotiable Bans
- **No E2E Business Logic in Contracts:** Contracts verify wire format, status codes, headers, and field shapes — never encode complex multi-step workflows or UI assertions inside a Pact test.
- **No Hardcoded Broker Secrets:** Pass `PACT_BROKER_BASE_URL` and `PACT_BROKER_TOKEN` strictly via environment variables / CI secrets; never commit tokens or generated `pacts/` files unless explicitly versioned.
- **No Shared Mutable Provider DB:** Provider verification must be idempotent across repeated runs (`green twice in a row`).
- **Lint & Green Twice:** Every change must pass `npm run lint` (Biome), `npm run typecheck`, and 2 consecutive `npm test` runs.
