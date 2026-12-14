---
name: network-mocking
description: Deterministic external API mocking skill (qa-network-mocking) for MSW, Playwright page.route/HAR replay, and Python respx/httpx MockTransport so E2E and integration tests never flake on third-party services.
---

Compatible with every preset. Adds the `qa-network-mocking` skill plus starter
mocking helpers for `web-e2e` (Playwright `page.route`), `vitest` (handler
registry for MSW), and `python-pytest` (`httpx.MockTransport` / `respx`).
