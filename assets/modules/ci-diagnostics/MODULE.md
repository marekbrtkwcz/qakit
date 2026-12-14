---
name: ci-diagnostics
description: CI failure observability skill (qa-ci-diagnostics) enforcing Playwright trace retain-on-failure, console/pageerror guards, X-Request-ID/traceparent correlation, and PII scrubbing before artifact upload.
---

Compatible with every preset. Adds the `qa-ci-diagnostics` skill plus starter
correlation and console-error guard helpers for `web-e2e`, `api-only`, and
`python-pytest`.
