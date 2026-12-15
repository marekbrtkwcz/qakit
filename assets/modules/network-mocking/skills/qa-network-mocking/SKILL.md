---
name: qa-network-mocking
description: Enforce deterministic mocking of unstable external APIs (MSW onUnhandledRequest error, Playwright page.route/HAR replay, Python respx/MockTransport) without mocking away your own backend contract.
---

# QA Network Mocking (Constraints Only)

## Non-Negotiable Rules
- **Mock the Boundary, Not Your Own App:** Mock unstable third-party dependencies (payment gateways, email/SMS providers, OAuth IdPs, external webhooks). Never mock your own backend API in full E2E/integration tests unless the test explicitly targets isolated frontend UI states.
- **Fail Closed on Unhandled Requests:** In MSW (`setupServer` / `setupWorker`) always configure `onUnhandledRequest: "error"`. In Playwright `page.route` and Python `respx`, fail loudly on unexpected outbound third-party calls so silent live network hits never slip into CI.
- **Reset Handlers Every Test:** Always restore/reset network mocks in framework teardown hooks (`afterEach(() => server.resetHandlers())`, Playwright per-test `page.route` / context cleanup, `pytest` fixture `yield`).
- **Keep Recorded HARs Deterministic & Scrubbed:** When using `page.routeFromHAR(...)` or recorded fixtures, strip all auth tokens, cookies, and PII before committing, and commit a contract test proving the mock payload still matches the provider schema.
- **Test Failure Modes Explicitly:** Use deterministic route overrides to cover `500`, `429` (rate limit), timeout, and malformed JSON responses instead of waiting for staging outages.
- **Ephemeral In-Memory Boundary Services (`127.0.0.1:0`):** When verifying outbound side effects (emails, webhooks, OAuth callbacks), spin up a local in-memory HTTP sink on ephemeral port `0` before the test and close it in teardown — never depend on shared staging inboxes or hardcoded ports.
- **Zero Sleep-Based Synchronization:** Wait on explicit network promises (`page.waitForResponse(...)`) or web-first assertions — never `page.waitForTimeout(...)` or `time.sleep(...)`.
