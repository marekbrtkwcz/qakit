---
name: security-reg
description: Security regression standards (BOLA/IDOR, BFLA, Mass Assignment, headers/cookies) with a target allowlist kill switch.
presets: ai-overlay, api-only, web-e2e
---

Starter tests are generated per preset: a Playwright `request` spec for `web-e2e` and a
`node:test` suite for `api-only`. With `ai-overlay` the module installs the skill only.
