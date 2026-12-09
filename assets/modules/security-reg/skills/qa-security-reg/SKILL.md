---
name: qa-security-reg
description: Enforce security regression testing standards (BOLA/IDOR, BFLA, Mass Assignment, headers/cookies), token redaction, and mandatory target allowlist kill switch.
---

# Security Regression Standards (Constraints Only)

## Mandatory Scope
- **Access Control:** Cover BOLA/IDOR (cross-tenant/cross-user object access) and BFLA (regular user calling admin/privileged endpoints).
- **Input Integrity:** Verify Mass Assignment protection (disallowed fields like `role`, `isAdmin`, `tenantId` must be ignored or rejected).
- **Transport & Session Hardening:** Assert security headers (`Content-Security-Policy`, `X-Content-Type-Options`, `Strict-Transport-Security`) and cookie flags (`HttpOnly`, `Secure`, `SameSite`).

## Non-Negotiable Safety Rules
- **Hard Kill Switch:** Every security regression suite MUST check an explicit target allowlist (`QAKIT_SEC_ALLOWLIST`) and abort immediately if `BASE_URL` is not allowlisted. Never target production.
- **Zero Secret Leakage:** Mask all tokens, cookies, and API keys (`redactSecret(...)`) before any log, trace, or assertion message.
- **No Destructive Payloads:** Security regression tests verify authorization and hardening boundaries — never run brute-force, DoS, or unapproved fuzzing payloads.
