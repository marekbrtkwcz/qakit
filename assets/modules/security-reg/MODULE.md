---
name: security-reg
description: Security regression standards (BOLA/IDOR, BFLA, Mass Assignment, headers/cookies) with a target allowlist kill switch.
presets: ai-overlay, api-only, go-api, web-e2e
---

Starter tests are generated per preset: a Playwright `request` spec for `web-e2e`,
a `node:test` suite for `api-only`, and a `net/http` suite for `go-api`.
With `ai-overlay` the module installs the skill only.

Besides the baseline security-header check, the suites contain configurable
probes for the three rule categories of the skill. Each probe targets an
explicit URL and skips (with a warning) when the variable is not set — baselines
never guess application internals:

- `QAKIT_SEC_BOLA_URL` — BOLA/IDOR: cross-user access to this URL must return 4xx/5xx.
- `QAKIT_SEC_BFLA_URL` (+ `QAKIT_SEC_BFLA_METHOD`, default `POST`) — BFLA: calling
  this privileged function must return 4xx/5xx.
- `QAKIT_SEC_MA_URL` (+ `QAKIT_SEC_MA_FIELDS`, default
  `{"role":"admin","isAdmin":true}`) — Mass Assignment: the POST must be rejected
  or the response must not reflect the elevated fields.
- `QAKIT_SEC_HEADERS` (optional JSON object) — headers attached to every probe
  (e.g. `{"Authorization":"Bearer <attacker-token>"}`).

Every probe URL is enforced by the `QAKIT_SEC_ALLOWLIST` kill switch: an origin
not on the explicit allowlist is never attacked. Without an explicit allowlist
the suites only run against the local default target and skip everything else.
