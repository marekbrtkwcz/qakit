---
name: security-reg
description: Security regression standards (BOLA/IDOR, BFLA, Mass Assignment, CORS, JWT, SSRF, Rate Limiting, headers/cookies, secret scan) with a target allowlist kill switch.
presets: ai-overlay, api-only, go-api, llm-evals, python-pytest, web-e2e
---

Starter tests are generated per preset: a Playwright `request` spec for `web-e2e`,
a `node:test` suite for `api-only`, a `net/http` suite for `go-api`, a `pytest` + `httpx`
suite for `python-pytest`, and a Vitest guardrail/injection baseline for `llm-evals`.
With `ai-overlay` the module installs the `qa-security-reg` skill and read-only `qa-security-auditor` role.

Besides the baseline security-header check, the suites contain configurable
probes for the three rule categories of the skill. Each probe targets an
explicit URL and skips (with a warning, and a `qakit-optin` comment so `qakit audit`
lists it as opt-in rather than failing) when the variable is not set — baselines
never guess application internals:

- `QAKIT_SEC_BOLA_URL` — BOLA/IDOR: cross-user access to this URL must return
  exactly 403 or 404.
- `QAKIT_SEC_BFLA_URL` (+ `QAKIT_SEC_BFLA_METHOD`, default `POST`) — BFLA: calling
  this privileged function must return exactly 403 or 404.
- `QAKIT_SEC_MA_URL` (+ `QAKIT_SEC_MA_FIELDS`, default
  `{"role":"admin","isAdmin":true}`) — Mass Assignment: the POST must be rejected
  or the response must not reflect the elevated fields; a 5xx fails the probe
  (a broken endpoint is not a security pass).
- `QAKIT_SEC_TOKEN` (required for every probe) — the authenticated identity
  under test, sent as `Authorization: Bearer <token>` unless `QAKIT_SEC_HEADERS`
  already carries an Authorization header. Without it the probes skip: a denial
  without an identity proves nothing. In CI configure it as an Actions
  **secret** (`secrets.QAKIT_SEC_TOKEN`) — repository variables are not masked
  in logs.
- `QAKIT_SEC_CONTROL_URL` (required for every probe) — a control endpoint the
  probe identity can reach (expect 2xx/3xx). The control attempt proves the
  token is valid and the app is healthy, so a 403/404 on the probe URL is a
  real authorization decision and not a broken endpoint or a rejected token.
- `QAKIT_SEC_HEADERS` (optional JSON object) — extra headers attached to every
  probe (e.g. `{"X-Tenant":"acme"}`).
- `QAKIT_SEC_JWT_URL` — JWT hardening probe (rejects `alg:none` and tampered
  signatures with 401/403).
- `QAKIT_SEC_SSRF_URL` (+ `QAKIT_SEC_SSRF_PARAM`, default `url`) — SSRF probe
  verifying internal/metadata destinations are rejected.
- `QAKIT_SEC_RATELIMIT_URL` (+ `QAKIT_SEC_RATELIMIT_BURST`) — burst probe
  verifying `429` or `RateLimit-*` headers under load.
- `QAKIT_SEC_REDIRECT_URL` (`web-e2e`) — open-redirect probe verifying external
  redirect targets are not followed/reflected.
- `QAKIT_SEC_LLM_URL` (`llm-evals`) — live prompt-injection & system-prompt
  leakage probe against an allowlisted LLM endpoint.

Every probe URL is enforced by the `QAKIT_SEC_ALLOWLIST` kill switch: an origin
not on the explicit allowlist is never attacked. Without an explicit allowlist
the suites only run against the local default target and skip everything else.
