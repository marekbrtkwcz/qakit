---
name: qa-security-reg
description: Enforce security regression testing standards (BOLA/IDOR, BFLA, Mass Assignment, CORS, JWT, Rate Limiting, SSRF, headers/cookies, secret scanning), token redaction, and mandatory target allowlist kill switch.
---

# Security Regression Standards (Constraints Only)

## Mandatory Scope
- **Access Control:** Cover BOLA/IDOR (cross-tenant/cross-user object access) and BFLA (regular user calling admin/privileged endpoints).
- **Input & Fetch Integrity:** Verify Mass Assignment protection (disallowed fields like `role`, `isAdmin`, `tenantId` must be ignored or rejected) and SSRF blocking (private/loopback/cloud-metadata URLs such as `169.254.169.254` must be rejected with `400`/`403`/`422`).
- **Auth & Abuse Controls:** Verify JWT hardening (`alg: none`, invalid signature, expired tokens -> `401`) and Rate Limiting (`429` or `RateLimit-*` enforcement on sensitive endpoints).
- **Transport, CORS & Session Hardening:** Assert security headers (`Content-Security-Policy`, `X-Content-Type-Options`, `Strict-Transport-Security`), cookie flags (`HttpOnly`, `Secure`, `SameSite`), and safe CORS (never reflect arbitrary `Origin` with `Access-Control-Allow-Credentials: true`).
- **Secret Hygiene:** Keep a deterministic secret-pattern scan over test files so live API keys, tokens, or private keys can never be committed.
- **LLM Guardrails (when testing LLM/RAG features):** Cover direct and indirect prompt injection (including untrusted retrieved context or tool outputs), PII/secret leakage in model responses, strict output-schema enforcement, and fail-closed refusal behavior.
- **Test Artifact & PII Hygiene:** Use synthetic/anonymized fixtures instead of production data copies, and scrub PII/tokens from traces, screenshots, and HAR files before uploading CI artifacts.

## Non-Negotiable Safety Rules
- **Hard Kill Switch:** Every security regression suite MUST compare exact URL origins (`new URL(x).origin`) against an explicit allowlist (`QAKIT_SEC_ALLOWLIST`) — never use `startsWith(...)` — and abort immediately if the target origin is not in an explicitly configured allowlist. Never target production. Without an explicit `QAKIT_SEC_ALLOWLIST`, suites MUST skip (not run) against any target other than the local default — never auto-allow the target URL.
- **Denials must be specific:** A BOLA/BFLA denial MUST assert exactly `403` or `404` — never "any 4xx/5xx". A `401` means the token was not applied, and `5xx` means the endpoint is broken; neither is a security pass.
- **Probes are authenticated with a control attempt:** Every authenticated probe MUST run with an explicit identity (`QAKIT_SEC_TOKEN`) and a control request to a reachable endpoint (`QAKIT_SEC_CONTROL_URL`) that the identity can access. Without a passing control, a denial on the probe URL proves nothing — skip or fail, never pass.
- **Declared Opt-in Skips:** A probe that skips until configured carries an adjacent `qakit-optin: env=QAKIT_SEC_..._URL reason="..."` naming the variables its skip condition reads, so `qakit audit` stays green without hiding real skips. Never use it on a configured probe that fails.
- **Zero Secret Leakage:** Mask all tokens, cookies, and API keys (`redactSecret(...)`) before any log, trace, or assertion message.
- **No Destructive Payloads:** Security regression tests verify authorization and hardening boundaries — never run brute-force, DoS, or unapproved fuzzing payloads.
